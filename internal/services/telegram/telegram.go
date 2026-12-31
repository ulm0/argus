package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ulm0/argus/internal/config"
	"github.com/ulm0/argus/internal/logger"
)

const (
	telegramAPI = "https://api.telegram.org"

	onlineCacheTTL = 30 * time.Second
)

type SentryEvent struct {
	EventDir  string    `json:"event_dir"`
	EventName string    `json:"event_name"`
	Timestamp time.Time `json:"timestamp"`
	Videos    []string  `json:"videos"`
	Type      string    `json:"type"` // "sentry" or "saved"
	// TextSent: the message arrived and the video did not yet.
	TextSent bool `json:"text_sent,omitempty"`
}

// eventRingBuf is a fixed-capacity circular buffer for SentryEvents.
// It avoids the repeated slice header shuffling and GC pressure of a plain []SentryEvent.
type eventRingBuf struct {
	buf  []SentryEvent
	head int
	tail int
	size int
}

func newEventRingBuf(cap int) eventRingBuf {
	if cap <= 0 {
		cap = 50
	}
	return eventRingBuf{buf: make([]SentryEvent, cap)}
}

func (r *eventRingBuf) Len() int { return r.size }

func (r *eventRingBuf) toSlice() []SentryEvent {
	if r.size == 0 {
		return nil
	}
	out := make([]SentryEvent, r.size)
	for i := 0; i < r.size; i++ {
		out[i] = r.buf[(r.head+i)%len(r.buf)]
	}
	return out
}

// push adds e, silently dropping the oldest entry if the buffer is full.
func (r *eventRingBuf) push(e SentryEvent) {
	if r.size == len(r.buf) {
		r.buf[r.head] = SentryEvent{}
		r.head = (r.head + 1) % len(r.buf)
		r.size--
	}
	r.buf[r.tail] = e
	r.tail = (r.tail + 1) % len(r.buf)
	r.size++
}

// pop removes and returns the oldest entry.
func (r *eventRingBuf) pop() (SentryEvent, bool) {
	if r.size == 0 {
		return SentryEvent{}, false
	}
	e := r.buf[r.head]
	r.buf[r.head] = SentryEvent{}
	r.head = (r.head + 1) % len(r.buf)
	r.size--
	return e, true
}

// pushFront re-inserts e at the front (highest priority), dropping the newest if full.
func (r *eventRingBuf) pushFront(e SentryEvent) {
	if r.size == len(r.buf) {
		r.tail = (r.tail - 1 + len(r.buf)) % len(r.buf)
		r.buf[r.tail] = SentryEvent{}
		r.size--
	}
	r.head = (r.head - 1 + len(r.buf)) % len(r.buf)
	r.buf[r.head] = e
	r.size++
}

type Service struct {
	cfg      *config.Config
	mu       sync.Mutex
	queue    eventRingBuf
	stopCh   chan struct{}
	drainCh  chan struct{}
	stopOnce sync.Once
	watcher  *SentryWatcher

	// cfgMu guards the mutable Telegram config fields (BotToken, ChatID,
	// OfflineMode, VideoQuality) that Configure writes at runtime while the
	// watcher and queue goroutines read them.
	cfgMu sync.Mutex

	// saveMu serializes queue-file persistence so concurrent saveQueue calls
	// cannot interleave writes to the shared temp file.
	saveMu sync.Mutex

	api      string        // telegramAPI, but in tests
	clipWait time.Duration // how long the car may take to copy the clip
	tmpDir   string        // in RAM: what is made for a message never touches the card
	lastErr  string        // guarded by mu: why the last message or video did not arrive
	saved    []byte        // guarded by saveMu: what the queue file holds
	// only the queue's goroutine: a failed send waits longer each time
	fails   int
	retryAt time.Time

	httpClient      *http.Client
	httpClientVideo *http.Client

	onlineMu  sync.Mutex
	onlineVal bool
	onlineExp time.Time
}

func NewService(cfg *config.Config) *Service {
	maxQ := cfg.Telegram.MaxQueueSize
	if maxQ <= 0 {
		maxQ = 50
	}
	return &Service{
		cfg:             cfg,
		queue:           newEventRingBuf(maxQ),
		stopCh:          make(chan struct{}),
		drainCh:         make(chan struct{}, 1),
		api:             telegramAPI,
		clipWait:        4 * time.Minute,
		tmpDir:          "/run/argus-telegram",
		httpClient:      &http.Client{Timeout: 15 * time.Second},
		httpClientVideo: &http.Client{Timeout: 10 * time.Minute}, // 50 MB over a phone's hotspot
	}
}

// Start begins watching for Sentry events and processing the queue. The watcher
// and queue run regardless of Telegram.Enabled so that enabling alerting at
// runtime (via /api/telegram/configure or PATCH /api/config) takes effect
// without a restart; enqueue and send are gated on the live Enabled flag in
// onSentryEvent and drainQueue.
func (s *Service) Start(ctx context.Context) {
	s.loadQueue()

	s.watcher = NewSentryWatcher(s.cfg, s.onSentryEvent)
	s.watcher.wanted = func() bool { return s.cfg.Telegram.Enabled }
	go s.watcher.Start(ctx)

	go s.processQueue(ctx)

	logger.L.Debug("Telegram service started (alerting gated on config)")
}

// Stop halts the Telegram service. Safe to call multiple times.
func (s *Service) Stop() {
	s.stopOnce.Do(func() {
		close(s.stopCh)
		if s.watcher != nil {
			s.watcher.Stop()
		}
	})
}

// GetStatus returns the current Telegram service status.
func (s *Service) GetStatus() map[string]any {
	s.mu.Lock()
	qLen, lastErr := s.queue.Len(), s.lastErr
	s.mu.Unlock()

	s.cfgMu.Lock()
	botConfigured := s.cfg.Telegram.BotToken != ""
	chatID := s.cfg.Telegram.ChatID
	s.cfgMu.Unlock()

	return map[string]any{
		"enabled":        s.cfg.Telegram.Enabled,
		"queue_size":     qLen,
		"last_error":     lastErr,
		"max_queue":      s.cfg.Telegram.MaxQueueSize,
		"online":         s.isOnline(),
		"bot_configured": botConfigured,
		"chat_id":        chatID,
	}
}

// Configure updates the Telegram configuration. Empty values keep the stored
// setting: the UI clears the token field after every save, so an unconditional
// assignment would wipe the credentials whenever an unrelated field changes.
func (s *Service) Configure(botToken, chatID, offlineMode, videoQuality string) error {
	s.cfgMu.Lock()
	if botToken != "" {
		s.cfg.Telegram.BotToken = botToken
	}
	if chatID != "" {
		s.cfg.Telegram.ChatID = chatID
	}
	if offlineMode != "" {
		s.cfg.Telegram.OfflineMode = offlineMode
	}
	if videoQuality != "" {
		s.cfg.Telegram.VideoQuality = videoQuality
	}
	// Having both credentials IS the on switch. Nothing else in the UI writes
	// Enabled, so without this a user could save a token, get a successful test
	// message, and still never receive a single Sentry alert. ClearCredentials is
	// the off switch.
	s.cfg.Telegram.Enabled = s.cfg.Telegram.BotToken != "" && s.cfg.Telegram.ChatID != ""
	s.cfgMu.Unlock()
	return s.cfg.Save()
}

// ClearCredentials wipes the bot token and chat ID and turns alerting off.
// Configure treats an empty string as "keep the stored value", so without this
// there is no way to remove a token once saved.
func (s *Service) ClearCredentials() error {
	s.cfgMu.Lock()
	s.cfg.Telegram.BotToken = ""
	s.cfg.Telegram.ChatID = ""
	s.cfg.Telegram.Enabled = false
	s.cfgMu.Unlock()
	return s.cfg.Save()
}

// TestMessage sends a test message to verify the configuration.
func (s *Service) TestMessage() error {
	s.cfgMu.Lock()
	token := s.cfg.Telegram.BotToken
	chatID := s.cfg.Telegram.ChatID
	s.cfgMu.Unlock()

	if token == "" || chatID == "" {
		return fmt.Errorf("Telegram bot token and chat ID must be configured")
	}

	err := s.sendMessage("Argus Telegram alerting test message. Configuration is working correctly.")
	s.note(err)
	return err
}

func (s *Service) onSentryEvent(event SentryEvent) {
	if !s.cfg.Telegram.Enabled {
		return
	}
	s.cfgMu.Lock()
	offlineMode := s.cfg.Telegram.OfflineMode
	s.cfgMu.Unlock()
	if offlineMode == "discard" && !s.isOnline() {
		logger.L.WithField("event", event.EventName).Debug("Telegram: discarding event (offline, mode=discard)")
		return
	}

	s.mu.Lock()
	s.queue.push(event)
	s.mu.Unlock()

	logger.L.WithField("event", event.EventName).WithField("videos", len(event.Videos)).Info("Telegram: queued sentry event")

	s.saveQueue()

	select {
	case s.drainCh <- struct{}{}:
	default:
	}
}

func (s *Service) processQueue(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-s.stopCh:
			return
		case <-ticker.C:
			if time.Now().After(s.retryAt) {
				s.drainQueue(ctx)
			}
		case <-s.drainCh:
			s.drainQueue(ctx)
		}
	}
}

func (s *Service) drainQueue(ctx context.Context) {
	if !s.cfg.Telegram.Enabled || !s.isOnline() {
		return
	}

	for ctx.Err() == nil {
		s.mu.Lock()
		event, ok := s.queue.pop()
		s.mu.Unlock()
		if !ok {
			return
		}

		err := s.sendSentryAlert(ctx, &event)
		s.note(err)
		if err != nil {
			logger.L.WithError(err).WithField("event", event.EventName).Warn("Telegram: failed to send alert")
			s.cfgMu.Lock()
			keep := s.cfg.Telegram.OfflineMode != "discard" || !isNetworkError(err)
			s.cfgMu.Unlock()
			if keep {
				s.mu.Lock()
				s.queue.pushFront(event)
				s.mu.Unlock()
			}
			s.saveQueue()
			s.fails++
			s.retryAt = time.Now().Add(min(30*time.Second<<min(s.fails, 5), 10*time.Minute))
			return
		}
		s.fails, s.retryAt = 0, time.Time{}
		s.saveQueue()
	}
}

// note keeps the last problem for the web UI; nil clears it.
func (s *Service) note(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastErr = ""
	if err != nil {
		s.lastErr = err.Error()
	}
}

// eventDir is where the event is now: the drive is mounted at another place in edit mode than when it was queued.
func (s *Service) eventDir(e SentryEvent) string {
	folder := "SentryClips"
	if e.Type == "saved" {
		folder = "SavedClips"
	}
	for _, ro := range []bool{true, false} {
		dir := filepath.Join(s.cfg.MountPath("part1", ro), "TeslaCam", folder, e.EventName)
		if fi, err := os.Stat(dir); err == nil && fi.IsDir() {
			return dir
		}
	}
	return e.EventDir
}

// sendSentryAlert sends the message at once and then the video or picture. An error means it is worth trying again; what
// Telegram will never take is only noted in the log and in the chat.
func (s *Service) sendSentryAlert(ctx context.Context, e *SentryEvent) error {
	dir := s.eventDir(*e)
	info := readEvent(dir)
	if !e.TextSent {
		header := "🚨 Sentry Mode event"
		if e.Type == "saved" {
			header = "💾 Saved clip"
		}
		at := info.at
		if at.IsZero() {
			at = e.Timestamp
		}
		if err := s.sendMessage(fmt.Sprintf("%s\n\n📅 %s\n📹 %d cameras", header, at.Format("2006-01-02 15:04:05"), countCameras(dir))); err != nil {
			return err
		}
		e.TextSent = true
	}

	s.cfgMu.Lock()
	quality := s.cfg.Telegram.VideoQuality
	s.cfgMu.Unlock()
	log := logger.L.WithField("event", e.EventName).WithField("quality", quality)
	m, err := s.prepareMedia(ctx, *e, quality)
	if err == nil {
		err = s.sendMedia(m, e.EventName)
		m.discard()
	}
	if err == nil || ctx.Err() != nil {
		return ctx.Err()
	}
	if isNetworkError(err) {
		return err
	}
	log.WithError(err).Warn("Telegram: video not sent, sending a picture")
	if quality != "thumbnail" {
		if m, err = s.prepareMedia(ctx, *e, "thumbnail"); err == nil {
			err = s.sendMedia(m, e.EventName)
			m.discard()
		}
		if err == nil || isNetworkError(err) {
			return err
		}
	}
	log.WithError(err).Warn("Telegram: no picture either")
	return s.sendMessage("There is no video of this event to send. Open Argus to see what was recorded.")
}

// prepareMedia waits for the clip: the car creates the event first and copies the clips after.
func (s *Service) prepareMedia(ctx context.Context, e SentryEvent, quality string) (media, error) {
	if err := os.MkdirAll(s.tmpDir, 0700); err != nil {
		return media{}, err
	}
	for {
		dir := s.eventDir(e)
		info := readEvent(dir)
		if info.at.IsZero() {
			info.at = e.Timestamp
		}
		c, err := findClip(dir, info)
		if err == nil {
			var m media
			if m, err = prepare(ctx, c, quality, s.tmpDir); err == nil {
				return m, nil
			}
		}
		if ctx.Err() != nil || time.Since(e.Timestamp) > s.clipWait {
			return media{}, err
		}
		select {
		case <-ctx.Done():
			return media{}, ctx.Err()
		case <-time.After(min(15*time.Second, s.clipWait/4)):
		}
	}
}

// redactToken strips the bot token from an error before it is logged. HTTP
// client failures are *url.Error and embed the full request URL, which
// contains the token (…/bot<TOKEN>/sendMessage); logging it verbatim would
// leak the credential into the journal.
func (s *Service) redactToken(err error) error {
	if err == nil {
		return nil
	}
	msg := err.Error()
	s.cfgMu.Lock()
	t := s.cfg.Telegram.BotToken
	s.cfgMu.Unlock()
	if t != "" {
		msg = strings.ReplaceAll(msg, t, "***")
	}
	return fmt.Errorf("%s", msg)
}

// apiError is an answer from Telegram that says no.
type apiError struct {
	code int
	text string
}

func (e *apiError) Error() string {
	switch {
	case e.code == http.StatusUnauthorized || e.code == http.StatusNotFound:
		return "Telegram does not know this bot token"
	case strings.Contains(e.text, "chat not found"):
		return "Telegram does not find this chat ID: send your bot a message first, and check the ID"
	}
	return "Telegram says: " + e.text
}

// isNetworkError is a problem that goes away: no answer, a server error, or too many messages.
func isNetworkError(err error) bool {
	var a *apiError
	var u *url.Error
	switch {
	case errors.As(err, &a):
		return a.code >= 500 || a.code == http.StatusTooManyRequests
	case errors.As(err, &u), errors.Is(err, errNoAnswer):
		return true
	}
	return false
}

var errNoAnswer = errors.New("Telegram did not answer")

func (s *Service) credentials() (token, chatID string) {
	s.cfgMu.Lock()
	defer s.cfgMu.Unlock()
	return strings.TrimSpace(s.cfg.Telegram.BotToken), strings.TrimSpace(s.cfg.Telegram.ChatID)
}

func (s *Service) post(client *http.Client, token, method, contentType string, body io.Reader) error {
	resp, err := client.Post(s.api+"/bot"+token+"/"+method, contentType, body)
	if err != nil {
		return fmt.Errorf("%w: %v", errNoAnswer, s.redactToken(err))
	}
	defer resp.Body.Close()
	var answer struct {
		Description string `json:"description"`
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		_ = json.Unmarshal(raw, &answer)
		if answer.Description == "" {
			answer.Description = resp.Status
		}
		return &apiError{resp.StatusCode, answer.Description}
	}
	return nil
}

func (s *Service) sendMessage(text string) error {
	token, chatID := s.credentials()
	data, err := json.Marshal(map[string]string{"chat_id": chatID, "text": text})
	if err != nil {
		return fmt.Errorf("marshal message: %w", err)
	}
	return s.post(s.httpClient, token, "sendMessage", "application/json", bytes.NewReader(data))
}

// NotifyText sends a plain text message via the Telegram bot.
// It is a no-op if Telegram is not configured or if the service is offline.
func (s *Service) NotifyText(text string) error {
	if !s.cfg.Telegram.Enabled {
		return nil
	}
	if !s.isOnline() {
		return nil
	}
	return s.sendMessage(text)
}

func (s *Service) sendMedia(m media, caption string) error {
	f, err := os.Open(m.path)
	if err != nil {
		return err
	}
	method, field := "sendVideo", "video"
	if m.photo {
		method, field = "sendPhoto", "photo"
	}
	token, chatID := s.credentials()

	// Stream the multipart body through a pipe so the clip is never in RAM as a whole on the memory-constrained Pi.
	pr, pw := io.Pipe()
	writer := multipart.NewWriter(pw)
	go func() {
		defer f.Close()
		err := writer.WriteField("chat_id", chatID)
		if err == nil {
			err = writer.WriteField("caption", caption)
		}
		if err == nil && !m.photo {
			err = writer.WriteField("supports_streaming", "true")
		}
		var part io.Writer
		if err == nil {
			part, err = writer.CreateFormFile(field, filepath.Base(m.path))
		}
		if err == nil {
			_, err = io.Copy(part, f)
		}
		if err == nil {
			err = writer.Close()
		}
		pw.CloseWithError(err)
	}()
	err = s.post(s.httpClientVideo, token, method, writer.FormDataContentType(), pr)
	_ = pr.Close() // an answer before the end of the upload: let the writer go
	return err
}

func (s *Service) queueFilePath() string {
	return filepath.Join(s.cfg.GadgetDir, "telegram_queue.json")
}

func (s *Service) saveQueue() {
	s.mu.Lock()
	events := s.queue.toSlice()
	s.mu.Unlock()

	data, err := json.Marshal(events)
	if err != nil {
		logger.L.WithError(err).Warn("Telegram: failed to marshal queue")
		return
	}

	s.saveMu.Lock()
	defer s.saveMu.Unlock()
	if bytes.Equal(data, s.saved) || (s.saved == nil && len(events) == 0) {
		return
	}

	tmp := s.queueFilePath() + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		logger.L.WithError(err).Warn("Telegram: failed to write queue file")
		return
	}
	if err := os.Rename(tmp, s.queueFilePath()); err != nil {
		logger.L.WithError(err).Warn("Telegram: failed to save queue file")
		return
	}
	s.saved = data
}

func (s *Service) loadQueue() {
	data, err := os.ReadFile(s.queueFilePath())
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	if err != nil {
		logger.L.WithError(err).Warn("Telegram: failed to read queue file")
		return
	}

	s.saveMu.Lock()
	s.saved = data
	s.saveMu.Unlock()

	var events []SentryEvent
	if err := json.Unmarshal(data, &events); err != nil {
		logger.L.WithError(err).Warn("Telegram: failed to parse queue file")
		return
	}

	s.mu.Lock()
	for _, e := range events {
		s.queue.push(e)
	}
	s.mu.Unlock()

	if len(events) > 0 {
		logger.L.WithField("count", len(events)).Info("Telegram: restored queue from disk")
	}
}

// isOnline checks connectivity to Telegram's API, caching the result for onlineCacheTTL
// to avoid a blocking TCP dial on every queue tick and sentry event.
func (s *Service) isOnline() bool {
	s.onlineMu.Lock()
	if time.Now().Before(s.onlineExp) {
		v := s.onlineVal
		s.onlineMu.Unlock()
		return v
	}
	s.onlineMu.Unlock()

	host := "api.telegram.org:443"
	if u, err := url.Parse(s.api); err == nil && u.Port() != "" {
		host = u.Host
	}
	conn, err := net.DialTimeout("tcp", host, 5*time.Second)
	online := err == nil
	if online {
		conn.Close()
	}

	s.onlineMu.Lock()
	s.onlineVal = online
	s.onlineExp = time.Now().Add(onlineCacheTTL)
	s.onlineMu.Unlock()
	return online
}
