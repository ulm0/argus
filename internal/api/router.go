package api

import (
	"io"
	"io/fs"
	"net/http"
	"strings"

	gorillahandlers "github.com/gorilla/handlers"
	"github.com/gorilla/mux"

	"github.com/ulm0/argus/internal/api/handlers"
	"github.com/ulm0/argus/internal/api/middleware"
	"github.com/ulm0/argus/internal/config"
	"github.com/ulm0/argus/internal/services/archive"
	"github.com/ulm0/argus/internal/services/chime"
	"github.com/ulm0/argus/internal/services/telegram"
	"github.com/ulm0/argus/internal/services/webhook"
	system_ap "github.com/ulm0/argus/internal/system/ap"
)

// NewRouter sets up the gorilla/mux router with all routes and middleware.
// telegramSvc should be the process-wide instance started in run.go (Sentry watcher + queue); if nil, a new service is used.
func NewRouter(cfg *config.Config, webFS fs.FS, telegramSvc *telegram.Service, sentryEventsH *handlers.SentryEventsHandler, webhookSvc *webhook.Service, apMgr *system_ap.Manager, chimeSvc *chime.Service, archiveSvc *archive.Service, updateH *handlers.UpdateHandler, drivesH *handlers.DrivesHandler) http.Handler {
	r := mux.NewRouter()

	r.Use(middleware.RealIP)
	r.Use(middleware.Logging)
	r.Use(middleware.PanicRecovery)
	// Reject API requests with a non-local Host header (DNS-rebinding defense).
	r.Use(middleware.RequireLocalHost(cfg.Web.AllowedHosts))
	r.Use(func(next http.Handler) http.Handler {
		// Skip gzip compression for SSE endpoints — the compressor buffers output
		// and breaks flushing, so EventSource clients never receive events — and
		// for binary media routes, whose payloads (H.264/JPEG/PNG/MP3/WAV/ZIP) are
		// already compressed, so re-gzipping them only burns Pi CPU for near-zero
		// size gain while stripping Content-Length from the response.
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if isStreamPath(r) || isBinaryMediaPath(r) {
				next.ServeHTTP(w, r)
				return
			}
			gorillahandlers.CompressHandler(next).ServeHTTP(w, r)
		})
	})

	// Gate /api/ behind a session cookie (except the auth endpoints themselves).
	r.Use(middleware.RequireAuth(cfg, handlers.SessionCookie))

	maxBody := int64(cfg.Web.MaxUploadSizeMB) * 1024 * 1024
	r.Use(func(next http.Handler) http.Handler {
		// MaxBytesHandler wraps the ResponseWriter in a type that does not
		// implement http.Flusher, so skip it for SSE streaming endpoints.
		// The skip is keyed on the actual SSE route, NOT the client-controlled
		// Accept header — otherwise any caller could set Accept: text/event-stream
		// on an upload POST and bypass the only request-body size limit, reading
		// an unbounded body into RAM on a memory-constrained Pi.
		limited := http.MaxBytesHandler(next, maxBody)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if isStreamPath(r) {
				next.ServeHTTP(w, r)
				return
			}
			limited.ServeHTTP(w, r)
		})
	})

	modeH := handlers.NewModeHandler(cfg)
	videoH := handlers.NewVideoHandler(cfg)
	chimeH := handlers.NewChimeHandler(cfg, chimeSvc)
	lightshowH := handlers.NewLightshowHandler(cfg)
	wrapH := handlers.NewWrapHandler(cfg)
	musicH := handlers.NewMusicHandler(cfg)
	analyticsH := handlers.NewAnalyticsHandler(cfg)
	cleanupH := handlers.NewCleanupHandler(cfg)
	fsckH := handlers.NewFsckHandler(cfg)
	apH := handlers.NewAPHandler(apMgr)
	bluetoothH := handlers.NewBluetoothHandler()
	wifiH := handlers.NewWifiHandler(cfg)
	captiveH := handlers.NewCaptiveHandler(cfg)
	telegramH := handlers.NewTelegramHandler(cfg, telegramSvc)
	webhookH := handlers.NewWebhookHandler(cfg, webhookSvc)
	sambaH := handlers.NewSambaHandler(cfg)

	configH := handlers.NewConfigHandler(cfg)
	logsH := handlers.NewLogsHandler(cfg)
	authH := handlers.NewAuthHandler(cfg)

	archiveH := handlers.NewArchiveHandler(archiveSvc)
	powerH := handlers.NewSystemPowerHandler(cfg)

	// Captive portal detection endpoints (must be at root)
	r.HandleFunc("/hotspot-detect.html", captiveH.Detect).Methods("GET")
	r.HandleFunc("/library/test/success.html", captiveH.Detect).Methods("GET")
	r.HandleFunc("/generate_204", captiveH.Detect).Methods("GET")
	r.HandleFunc("/gen_204", captiveH.Detect).Methods("GET")
	r.HandleFunc("/connecttest.txt", captiveH.Detect).Methods("GET")
	r.HandleFunc("/ncsi.txt", captiveH.Detect).Methods("GET")
	r.HandleFunc("/redirect", captiveH.Detect).Methods("GET")
	r.HandleFunc("/success.txt", captiveH.Detect).Methods("GET")
	r.HandleFunc("/canonical.html", captiveH.Detect).Methods("GET")

	api := r.PathPrefix("/api").Subrouter()

	// Auth (login/logout/status are reachable without a session)
	api.HandleFunc("/login", authH.Login).Methods("POST")
	api.HandleFunc("/logout", authH.Logout).Methods("POST")
	api.HandleFunc("/auth/status", authH.Status).Methods("GET")
	api.HandleFunc("/auth/setup", authH.Setup).Methods("POST")

	// Mode control
	api.HandleFunc("/status", modeH.Status).Methods("GET")
	api.HandleFunc("/present", modeH.PresentUSB).Methods("POST")
	api.HandleFunc("/edit", modeH.EditUSB).Methods("POST")

	// AP control
	api.HandleFunc("/ap/force", apH.Force).Methods("POST")
	api.HandleFunc("/ap/configure", apH.Configure).Methods("POST")
	api.HandleFunc("/ap/share-internet", apH.ShareInternet).Methods("POST")
	api.HandleFunc("/ap/status", apH.Status).Methods("GET")

	// Bluetooth tethering (PAN upstream from a paired phone)
	api.HandleFunc("/bluetooth/status", bluetoothH.Status).Methods("GET")
	api.HandleFunc("/bluetooth/devices", bluetoothH.Devices).Methods("GET")
	api.HandleFunc("/bluetooth/power", bluetoothH.Power).Methods("POST")
	api.HandleFunc("/bluetooth/discoverable", bluetoothH.Discoverable).Methods("POST")
	api.HandleFunc("/bluetooth/scan", bluetoothH.Scan).Methods("GET")
	api.HandleFunc("/bluetooth/pair", bluetoothH.Pair).Methods("POST")
	api.HandleFunc("/bluetooth/remove", bluetoothH.Remove).Methods("POST")
	api.HandleFunc("/bluetooth/connect", bluetoothH.Connect).Methods("POST")
	api.HandleFunc("/bluetooth/disconnect", bluetoothH.Disconnect).Methods("POST")

	// WiFi
	api.HandleFunc("/wifi/configure", wifiH.Configure).Methods("POST")
	api.HandleFunc("/wifi/scan", wifiH.Scan).Methods("GET")
	api.HandleFunc("/wifi/dismiss-status", wifiH.DismissStatus).Methods("POST")
	api.HandleFunc("/wifi/status", wifiH.Status).Methods("GET")
	api.HandleFunc("/wifi/saved", wifiH.SavedNetworks).Methods("GET")
	api.HandleFunc("/wifi/forget", wifiH.ForgetNetwork).Methods("POST")
	api.HandleFunc("/wifi/autoconnect", wifiH.SetAutoConnect).Methods("POST")

	// Videos
	//
	// A folder is either a TeslaCam subfolder ("SentryClips") or a secondary
	// archive one ("archive/SentryClips"), so the {folder} var has to admit that
	// single optional prefix segment — with the default [^/]+ pattern every
	// archive route 404s. The prefix group is non-capturing so mux's var
	// indexing is unaffected.
	api.HandleFunc("/videos", videoH.List).Methods("GET")
	api.HandleFunc("/videos/{folder:(?:archive/)?[^/]+}/{event}", videoH.Event).Methods("GET")
	api.HandleFunc("/videos/stream/{rest:.*}", videoH.Stream).Methods("GET")
	api.HandleFunc("/videos/sei/{rest:.*}", videoH.SEI).Methods("GET")
	api.HandleFunc("/videos/telemetry/{rest:.*}", videoH.Telemetry).Methods("GET")
	api.HandleFunc("/videos/download/{rest:.*}", videoH.Download).Methods("GET")
	api.HandleFunc("/videos/export/{rest:.*}", videoH.Export).Methods("GET")
	api.HandleFunc("/videos/download-event/{folder:(?:archive/)?[^/]+}/{event}", videoH.DownloadEvent).Methods("GET")
	api.HandleFunc("/videos/thumbnail/{folder:(?:archive/)?[^/]+}/{event}", videoH.Thumbnail).Methods("GET")
	api.HandleFunc("/videos/session-detail/{folder:(?:archive/)?[^/]+}/{session}", videoH.SessionDetail).Methods("GET")
	api.HandleFunc("/videos/session-thumbnail/{folder:(?:archive/)?[^/]+}/{session}", videoH.SessionThumbnail).Methods("GET")
	api.HandleFunc("/videos/delete/{folder:(?:archive/)?[^/]+}/{event}", videoH.Delete).Methods("POST")
	api.HandleFunc("/videos/keep/{folder:(?:archive/)?[^/]+}/{event}", videoH.Keep).Methods("POST")

	// Lock chimes
	api.HandleFunc("/chimes", chimeH.List).Methods("GET")
	api.HandleFunc("/chimes/play/active", chimeH.PlayActive).Methods("GET")
	api.HandleFunc("/chimes/play/{filename}", chimeH.Play).Methods("GET")
	api.HandleFunc("/chimes/download/{filename}", chimeH.Download).Methods("GET")
	api.HandleFunc("/chimes/upload", chimeH.Upload).Methods("POST")
	api.HandleFunc("/chimes/upload-bulk", chimeH.UploadBulk).Methods("POST")
	api.HandleFunc("/chimes/set/{filename}", chimeH.SetActive).Methods("POST")
	api.HandleFunc("/chimes/delete/{filename}", chimeH.Delete).Methods("POST")
	api.HandleFunc("/chimes/rename/{old}/{new}", chimeH.Rename).Methods("POST")
	api.HandleFunc("/chimes/filenames", chimeH.Filenames).Methods("GET")

	// Chime scheduler
	api.HandleFunc("/chimes/schedules", chimeH.ListSchedules).Methods("GET")
	api.HandleFunc("/chimes/schedule/add", chimeH.AddSchedule).Methods("POST")
	api.HandleFunc("/chimes/schedule/{id}/toggle", chimeH.ToggleSchedule).Methods("POST")
	api.HandleFunc("/chimes/schedule/{id}/delete", chimeH.DeleteSchedule).Methods("POST")
	api.HandleFunc("/chimes/schedule/{id}", chimeH.GetSchedule).Methods("GET")
	api.HandleFunc("/chimes/schedule/{id}/edit", chimeH.EditSchedule).Methods("POST")

	// Chime groups
	api.HandleFunc("/chimes/groups", chimeH.ListGroups).Methods("GET")
	api.HandleFunc("/chimes/groups/create", chimeH.CreateGroup).Methods("POST")
	api.HandleFunc("/chimes/groups/{id}/update", chimeH.UpdateGroup).Methods("POST")
	api.HandleFunc("/chimes/groups/{id}/delete", chimeH.DeleteGroup).Methods("POST")
	api.HandleFunc("/chimes/groups/{id}/add-chime", chimeH.AddChimeToGroup).Methods("POST")
	api.HandleFunc("/chimes/groups/{id}/remove-chime", chimeH.RemoveChimeFromGroup).Methods("POST")
	api.HandleFunc("/chimes/groups/random-mode", chimeH.RandomMode).Methods("POST")

	// Boombox custom sounds (same pipeline as lock chimes, different folder)
	api.HandleFunc("/boombox", chimeH.ListBoombox).Methods("GET")
	api.HandleFunc("/boombox/upload", chimeH.UploadBoombox).Methods("POST")
	api.HandleFunc("/boombox/play/{filename}", chimeH.PlayBoombox).Methods("GET")
	api.HandleFunc("/boombox/delete/{filename}", chimeH.DeleteBoombox).Methods("POST")

	// Light shows
	api.HandleFunc("/lightshows", lightshowH.List).Methods("GET")
	api.HandleFunc("/lightshows/play/{partition}/{filename}", lightshowH.Play).Methods("GET")
	api.HandleFunc("/lightshows/download/{partition}/{baseName}", lightshowH.Download).Methods("GET")
	api.HandleFunc("/lightshows/upload", lightshowH.Upload).Methods("POST")
	api.HandleFunc("/lightshows/upload-multiple", lightshowH.UploadMultiple).Methods("POST")
	api.HandleFunc("/lightshows/delete/{partition}/{baseName}", lightshowH.Delete).Methods("POST")

	// Wraps
	api.HandleFunc("/wraps", wrapH.List).Methods("GET")
	api.HandleFunc("/wraps/thumbnail/{partition}/{filename}", wrapH.Thumbnail).Methods("GET")
	api.HandleFunc("/wraps/download/{partition}/{filename}", wrapH.Download).Methods("GET")
	api.HandleFunc("/wraps/upload", wrapH.Upload).Methods("POST")
	api.HandleFunc("/wraps/upload-multiple", wrapH.UploadMultiple).Methods("POST")
	api.HandleFunc("/wraps/delete/{partition}/{filename}", wrapH.Delete).Methods("POST")

	// Music
	api.HandleFunc("/music", musicH.List).Methods("GET")
	api.HandleFunc("/music/upload", musicH.Upload).Methods("POST")
	api.HandleFunc("/music/upload-chunk", musicH.UploadChunk).Methods("POST")
	api.HandleFunc("/music/delete/{rest:.*}", musicH.Delete).Methods("POST")
	api.HandleFunc("/music/delete-dir/{rest:.*}", musicH.DeleteDir).Methods("POST")
	api.HandleFunc("/music/move", musicH.Move).Methods("POST")
	api.HandleFunc("/music/mkdir", musicH.Mkdir).Methods("POST")
	api.HandleFunc("/music/play/{rest:.*}", musicH.Play).Methods("GET")

	// Analytics
	api.HandleFunc("/analytics", analyticsH.Dashboard).Methods("GET")
	api.HandleFunc("/analytics/partition-usage", analyticsH.PartitionUsage).Methods("GET")
	api.HandleFunc("/analytics/video-stats", analyticsH.VideoStats).Methods("GET")
	api.HandleFunc("/analytics/health", analyticsH.Health).Methods("GET")
	api.HandleFunc("/analytics/system", analyticsH.SystemMetrics).Methods("GET")

	// Cleanup
	api.HandleFunc("/cleanup/settings", cleanupH.GetSettings).Methods("GET")
	api.HandleFunc("/cleanup/settings", cleanupH.SaveSettings).Methods("POST")
	api.HandleFunc("/cleanup/preview", cleanupH.Preview).Methods("GET")
	api.HandleFunc("/cleanup/execute", cleanupH.Execute).Methods("POST")

	// Fsck
	api.HandleFunc("/fsck/start", fsckH.Start).Methods("POST")
	api.HandleFunc("/fsck/status", fsckH.Status).Methods("GET")
	api.HandleFunc("/fsck/cancel", fsckH.Cancel).Methods("POST")
	api.HandleFunc("/fsck/history", fsckH.History).Methods("GET")
	api.HandleFunc("/fsck/last-check/{partition}", fsckH.LastCheck).Methods("GET")

	// Gadget state
	api.HandleFunc("/gadget/state", modeH.GadgetState).Methods("GET")
	api.HandleFunc("/gadget/recover", modeH.RecoverGadget).Methods("POST")

	// Operation status
	api.HandleFunc("/operation/status", modeH.OperationStatus).Methods("GET")

	// Telegram
	api.HandleFunc("/telegram/status", telegramH.Status).Methods("GET")
	api.HandleFunc("/telegram/configure", telegramH.Configure).Methods("POST")
	api.HandleFunc("/telegram/test", telegramH.Test).Methods("POST")

	// Webhook
	api.HandleFunc("/webhook/status", webhookH.Status).Methods("GET")
	api.HandleFunc("/webhook/configure", webhookH.Configure).Methods("POST")

	// Sentry event stream (SSE)
	api.HandleFunc("/events/stream", sentryEventsH.Stream).Methods("GET")

	// Samba
	api.HandleFunc("/samba/status", sambaH.Status).Methods("GET")
	api.HandleFunc("/samba/set-password", sambaH.SetPassword).Methods("POST")
	api.HandleFunc("/samba/set-enabled", sambaH.SetEnabled).Methods("POST")
	api.HandleFunc("/samba/restart", sambaH.Restart).Methods("POST")
	api.HandleFunc("/samba/regenerate", sambaH.Regenerate).Methods("POST")

	// Archive (copy clips off the car when on a known WiFi network)
	api.HandleFunc("/archive/status", archiveH.Status).Methods("GET")
	api.HandleFunc("/archive/run", archiveH.Run).Methods("POST")

	// Update
	api.HandleFunc("/update/status", updateH.Status).Methods("GET")
	api.HandleFunc("/update/check", updateH.Check).Methods("POST")
	api.HandleFunc("/update/install", updateH.Install).Methods("POST")

	// Drives
	api.HandleFunc("/drives", drivesH.Status).Methods("GET")
	api.HandleFunc("/drives", drivesH.Recreate).Methods("POST")

	// System power
	api.HandleFunc("/system/reboot", powerH.Reboot).Methods("POST")
	api.HandleFunc("/system/poweroff", powerH.PowerOff).Methods("POST")

	// Config (editable settings)
	api.HandleFunc("/config", configH.Get).Methods("GET")
	api.HandleFunc("/config", configH.Patch).Methods("PATCH")

	// Logs (SSE journal stream)
	api.HandleFunc("/logs", logsH.Stream).Methods("GET")
	api.HandleFunc("/logs/units", logsH.Units).Methods("GET")

	// Serve embedded Next.js static files for all non-API routes.
	//
	// Next.js is built with trailingSlash:true, so every page is exported as a
	// directory containing index.html:
	//   /          → index.html
	//   /analytics → analytics/index.html
	//   /videos    → videos/index.html
	//
	// http.FileServer has a built-in redirect: a request for /foo/index.html is
	// 301'd to /foo/.  We avoid triggering that by never forwarding bare index.html
	// requests to FileServer; instead we open and stream the file ourselves via
	// serveFile, which bypasses the redirect.
	fileServer := http.FileServer(http.FS(webFS))
	r.PathPrefix("/").HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/")

		// Redirect /index.html → / so browsers always use the clean URL.
		if path == "index.html" {
			http.Redirect(w, r, "/", http.StatusMovedPermanently)
			return
		}

		// Root: serve index.html directly.
		if path == "" {
			serveFile(w, r, webFS, "index.html")
			return
		}

		// Exact asset match (JS, CSS, images, _next/…): let FileServer handle it.
		if info, err := fs.Stat(webFS, path); err == nil && !info.IsDir() {
			fileServer.ServeHTTP(w, r)
			return
		}

		// Directory route (e.g. /analytics or /analytics/): serve its index.html
		// directly to avoid the FileServer redirect loop on directory/index.html.
		// Walk up the path segments to find the deepest matching index.html so
		// that client-side pages under a route prefix (e.g. /videos/Folder/Event)
		// are served by their parent shell (videos/index.html) rather than the
		// root, giving the correct Next.js page component a chance to render.
		clean := strings.TrimSuffix(path, "/")
		for seg := clean; seg != ""; seg = parentPath(seg) {
			if _, err := fs.Stat(webFS, seg+"/index.html"); err == nil {
				serveFile(w, r, webFS, seg+"/index.html")
				return
			}
		}

		// Fallback: serve the root index.html for any unknown path.
		serveFile(w, r, webFS, "index.html")
	})

	return r
}

// isStreamPath reports whether the request targets one of the two Server-Sent
// Events endpoints, which need the response Flusher intact and must not be gzip
// buffered. Both are GET with no request body, so exempting them from the body
// limit is safe — unlike trusting the client's Accept header would be.
func isStreamPath(r *http.Request) bool {
	switch r.URL.Path {
	case "/api/events/stream", "/api/logs":
		return true
	}
	return false
}

// isBinaryMediaPath reports whether the request targets a route that serves
// already-compressed or binary media (video, ZIP, images, audio) via
// http.ServeFile/ServeContent. These must bypass gzip: re-compressing
// H.264/JPEG/PNG/MP3/WAV/ZIP wastes CPU on the Pi for near-zero size gain, and
// gorilla's CompressHandler strips Content-Length, degrading download-size
// reporting and Range semantics. JSON/text API routes (including the JSON
// endpoints under /api/videos such as sei, telemetry and session-detail) are
// intentionally excluded here so they still benefit from compression.
func isBinaryMediaPath(r *http.Request) bool {
	p := r.URL.Path
	return strings.HasPrefix(p, "/api/videos/stream/") ||
		strings.HasPrefix(p, "/api/videos/download/") ||
		strings.HasPrefix(p, "/api/videos/download-event/") ||
		strings.HasPrefix(p, "/api/videos/export/") ||
		strings.HasPrefix(p, "/api/videos/thumbnail/") ||
		strings.HasPrefix(p, "/api/videos/session-thumbnail/") ||
		strings.HasPrefix(p, "/api/chimes/play/") ||
		strings.HasPrefix(p, "/api/chimes/download/") ||
		strings.HasPrefix(p, "/api/boombox/play/") ||
		strings.HasPrefix(p, "/api/music/play/") ||
		strings.HasPrefix(p, "/api/lightshows/play/") ||
		strings.HasPrefix(p, "/api/lightshows/download/") ||
		strings.HasPrefix(p, "/api/wraps/thumbnail/") ||
		strings.HasPrefix(p, "/api/wraps/download/")
}

// serveFile streams a single file from the embedded FS without going through
// http.FileServer, preventing its /dir/index.html → /dir/ redirect loop.
func serveFile(w http.ResponseWriter, r *http.Request, webFS fs.FS, name string) {
	f, err := webFS.Open(name)
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	defer f.Close()

	stat, err := f.Stat()
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	http.ServeContent(w, r, name, stat.ModTime(), f.(io.ReadSeeker))
}

// parentPath returns the parent directory of a slash-separated path segment.
// Returns "" when there is no parent (i.e. the path is already a root segment).
func parentPath(p string) string {
	idx := strings.LastIndex(p, "/")
	if idx <= 0 {
		return ""
	}
	return p[:idx]
}
