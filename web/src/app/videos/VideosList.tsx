"use client";

import { Calendar } from "@/components/ui/calendar";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import { useEffect, useState, useCallback, useRef } from "react";
import { usePathname } from "next/navigation";
import * as api from "@/lib/api";
import type {
  AppStatus,
  VideoFolder,
  VideoEvent,
  SessionGroup,
  VideoEventsResponse,
  VideoSessionsResponse,
  VideoListResponse,
} from "@/lib/types";
import { useToast } from "@/components/Toast";
import { useConfirm } from "@/components/ConfirmDialog";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Badge } from "@/components/ui/badge";
import { cn } from "@/lib/utils";
import PageHeader from "@/components/PageHeader";
import { Card } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import { Alert, AlertAction, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { CalendarDays, Camera, ChevronRight, Download, FileVideo, Lock, Star, Trash2, TriangleAlert, Video } from "lucide-react";
import { eventReasonKind, formatEventReason } from "@/lib/eventReason";
import { formatMegabytes } from "@/lib/format";

const DEFAULT_TAB = "SavedClips";

// Reason chips filter the already-loaded page client-side — no extra work for
// the Pi.
const REASON_FILTERS = ["All", "Sentry", "Honk", "Saved"] as const;
type ReasonFilter = (typeof REASON_FILTERS)[number];

function matchesReason(raw: string | undefined, filter: ReasonFilter): boolean {
  if (filter === "All") return true;
  // A honk is a user_* value too, so it is tested on its label and then kept
  // out of Saved — everything else user_* is a manual save.
  const isHonk = formatEventReason(raw) === "Honk";
  if (filter === "Honk") return isHonk;
  // Bucket by prefix, not by the label table: a `sentry_*` value Tesla only
  // just invented still belongs under Sentry instead of silently vanishing
  // from the list the moment someone filters.
  const kind = eventReasonKind(raw);
  if (filter === "Sentry") return kind === "sentry";
  return kind === "user" && !isHonk;
}

// The session id and the folder both come off the drive, so a name holding "#"
// or "?" has to be percent-encoded per segment or the request truncates.
// api.ts's own encodePath isn't exported, so this mirrors it at the call site.
function sessionThumbnailURL(folder: string, session: string): string {
  const path = folder.split("/").map(encodeURIComponent).join("/");
  return `/api/videos/session-thumbnail/${path}/${encodeURIComponent(session)}`;
}

// /videos and /videos/{folder} both render this component (see app/videos/page.tsx).
// Pull the folder out of the path so the breadcrumb link in VideoEvent
// (e.g. /videos/SentryClips) actually lands on the matching tab instead of
// silently defaulting to SavedClips. Archive folders are two segments.
function tabFromPath(pathname: string | null): string {
  if (!pathname) return DEFAULT_TAB;
  const parts = pathname.replace(/^\/videos\/?/, "").split("/").filter(Boolean);
  if (!parts.length) return DEFAULT_TAB;
  return parts[0] === "archive" && parts[1] ? `${parts[0]}/${parts[1]}` : parts[0];
}

// Tabs come from whatever directories exist on the drive, which on a FAT/exFAT
// stick includes filesystem bookkeeping nobody recorded. Dot-directories cover
// .Trash-1000/.Spotlight-V100/.fseventsd; the rest are Windows' own.
const JUNK_DIRS = new Set([
  "System Volume Information",
  "$RECYCLE.BIN",
  "RECYCLER",
  "found.000",
  "LOST.DIR",
]);

function isRealFolder(f: VideoFolder): boolean {
  const base = f.path.split("/").pop() ?? f.path;
  return !base.startsWith(".") && !JUNK_DIRS.has(base);
}

function formatDate(ts: string): string {
  if (!ts) return "—";
  try {
    return new Date(ts).toLocaleDateString(undefined, {
      month: "short",
      day: "numeric",
      year: "numeric",
      hour: "2-digit",
      minute: "2-digit",
    });
  } catch {
    return ts;
  }
}

export default function VideosListPage() {
  const pathname = usePathname();
  const { showToast } = useToast();
  const confirm = useConfirm();
  const [folders, setFolders] = useState<VideoFolder[]>([]);
  // Empty means the TeslaCam drive isn't mounted — a different story from
  // "this folder has no events".
  const [teslacamPath, setTeslacamPath] = useState<string | null>(null);
  const [status, setStatus] = useState<AppStatus | null>(null);
  const [tab, setTab] = useState<string>(() => tabFromPath(pathname));
  const [before, setBefore] = useState("");
  const [dateOpen, setDateOpen] = useState(false);
  const [reasonFilter, setReasonFilter] = useState<ReasonFilter>("All");
  const [selected, setSelected] = useState<Set<string>>(new Set());

  // Keep the active tab in sync with the URL when the user clicks the
  // breadcrumb back to /videos/{folder} from an event detail page.
  useEffect(() => {
    const next = tabFromPath(pathname);
    setTab((prev) => (prev === next ? prev : next));
  }, [pathname]);

  const selectTab = useCallback((tab: string) => {
    setTab(tab);
    setSelected(new Set());
    // Reflect the tab in the URL so the breadcrumb stays consistent and
    // back/forward navigation feels right. We use replaceState rather than
    // pushState so each tab click doesn't accumulate history entries.
    if (typeof window !== "undefined") {
      window.history.replaceState(null, "", `/videos/${tab}`);
    }
  }, []);
  const [events, setEvents] = useState<VideoEvent[]>([]);
  const [sessions, setSessions] = useState<SessionGroup[]>([]);
  const [page, setPage] = useState(0);
  const [hasNext, setHasNext] = useState(false);
  const [loading, setLoading] = useState(true);
  const [loadingMore, setLoadingMore] = useState(false);
  const [loadingEvents, setLoadingEvents] = useState(false);
  const [loadError, setLoadError] = useState(false);
  const [editMode, setEditMode] = useState(false);
  const [deleting, setDeleting] = useState<string | null>(null);
  const [bulkBusy, setBulkBusy] = useState(false);
  const [thumbFailed, setThumbFailed] = useState<Set<string>>(new Set());
  const sentinelRef = useRef<HTMLDivElement>(null);
  const reqRef = useRef(0);

  // The URL can name a folder the device doesn't have (a stale link, or
  // /videos/local); fall back to the first real one rather than querying it.
  const activeTab =
    !folders.length || folders.some((f) => f.path === tab) ? tab : folders[0].path;
  const isRecent = activeTab.endsWith("RecentClips");
  const canEdit = status?.mode === "edit";

  const loadFolders = useCallback(() => {
    api
      .getVideos()
      .then((res) => {
        const data = res as VideoListResponse;
        setFolders((data.folders || []).filter(isRealFolder));
        setTeslacamPath(data.teslacam_path ?? "");
        setLoadError(false);
      })
      .catch(() => setLoadError(true))
      .finally(() => setLoading(false));
  }, []);

  useEffect(() => {
    loadFolders();
    // Deleting is rejected outside edit mode server-side, so the controls that
    // would 403 stay hidden until the device is actually in edit mode.
    api.getStatus().then(setStatus).catch(() => {});
  }, [loadFolders]);

  const loadEvents = useCallback(
    async (folder: string, pageNum: number, append = false) => {
      const reqId = ++reqRef.current;
      if (!append) {
        setLoadingMore(false);
        setLoadingEvents(true);
      } else setLoadingMore(true);

      try {
        if (folder.endsWith("RecentClips")) {
          const res = (await api.getVideos(
            folder,
            pageNum,
            20,
            "sessions",
          )) as VideoSessionsResponse;
          if (reqId !== reqRef.current) return;
          setSessions((prev) =>
            append ? [...prev, ...(res.sessions || [])] : res.sessions || [],
          );
          setEvents([]);
          setHasNext(res.has_next);
        } else {
          const res = (await api.getVideos(
            folder,
            pageNum,
            20,
            undefined,
            before || undefined,
          )) as VideoEventsResponse;
          if (reqId !== reqRef.current) return;
          setEvents((prev) =>
            append ? [...prev, ...(res.events || [])] : res.events || [],
          );
          setSessions([]);
          setHasNext(res.has_next);
        }
        setPage(pageNum);
        setLoadError(false);
      } catch {
        if (reqId !== reqRef.current) return;
        // Without this the empty state would claim the clips don't exist —
        // a lie worth avoiding right after an incident.
        setLoadError(true);
      } finally {
        if (reqId === reqRef.current) {
          setLoadingMore(false);
          setLoadingEvents(false);
        }
      }
    },
    [before],
  );

  useEffect(() => {
    if (!folders.length) return;
    setEvents([]);
    setSessions([]);
    setPage(0);
    setHasNext(false);
    loadEvents(activeTab, 0);
    // folders.length is a dependency: activeTab often doesn't change when the
    // folder list arrives, but that's the point at which loading may proceed.
  }, [activeTab, folders.length, loadEvents]);

  useEffect(() => {
    if (!hasNext || loadingMore) return;
    const sentinel = sentinelRef.current;
    if (!sentinel) return;

    const observer = new IntersectionObserver(
      (entries) => {
        if (entries[0].isIntersecting && hasNext && !loadingMore) {
          loadEvents(activeTab, page + 1, true);
        }
      },
      { threshold: 0.1 },
    );

    observer.observe(sentinel);
    return () => observer.disconnect();
  }, [hasNext, loadingMore, page, activeTab, loadEvents]);

  const handleDelete = async (event: string) => {
    if (!(await confirm(`Delete event "${event}"?`, { destructive: true, confirmLabel: "Delete" }))) return;
    setDeleting(event);
    try {
      await api.deleteEvent(activeTab, event);
      setEvents((prev) => prev.filter((e) => e.name !== event));
      showToast("Event deleted");
    } catch (e) {
      showToast(e instanceof Error ? e.message : "Delete failed", false);
    } finally {
      setDeleting(null);
    }
  };

  const deleteSelected = async () => {
    const names = [...selected];
    if (
      !names.length ||
      !(await confirm(`Delete ${names.length} events?`, { destructive: true, confirmLabel: "Delete" }))
    )
      return;
    setBulkBusy(true);
    let failed = 0;
    // Sequential: the Pi has one core and no bulk endpoint.
    for (const name of names) {
      try {
        await api.deleteEvent(activeTab, name);
        setEvents((prev) => prev.filter((e) => e.name !== name));
      } catch {
        failed += 1;
      }
    }
    setSelected(new Set());
    setBulkBusy(false);
    showToast(
      failed
        ? `Deleted ${names.length - failed}, ${failed} failed`
        : `Deleted ${names.length} events`,
      failed === 0,
    );
  };

  const toggleKeep = async (name: string) => {
    try {
      const res = await api.keepEvent(activeTab, name);
      setEvents((prev) =>
        prev.map((e) => (e.name === name ? { ...e, kept: res.kept } : e)),
      );
      showToast(res.kept ? "Pinned — cleanup will skip it" : "Unpinned");
    } catch (e) {
      showToast(e instanceof Error ? e.message : "Failed to pin", false);
    }
  };

  const toggleSelected = (name: string) => {
    setSelected((prev) => {
      const next = new Set(prev);
      if (next.has(name)) next.delete(name);
      else next.add(name);
      return next;
    });
  };

  const markThumbFailed = (key: string) =>
    setThumbFailed((prev) => (prev.has(key) ? prev : new Set(prev).add(key)));

  const visibleEvents = events.filter((ev) => matchesReason(ev.reason, reasonFilter));

  const activeFolder = folders.find((f) => f.path === activeTab);
  const eventGroups = groupByDay(visibleEvents);

  if (loading) {
    return (
      <div className="w-full space-y-5 p-5 lg:p-8">
        <PageHeader title="Videos" />
        <Skeleton className="h-11 rounded-xl" />
        <RowSkeletons />
      </div>
    );
  }

  return (
    <div className="w-full space-y-5 p-5 lg:p-8">
      <PageHeader
        title="Videos"
        description={
          activeFolder
            ? `${activeFolder.count} ${activeFolder.count === 1 ? "event" : "events"} in ${folderLabel(activeFolder.name)}`
            : "Sentry and dashcam events on the drive"
        }
        actions={
          <>
            <Button asChild variant="outline" size="sm" className="bg-card/70">
              <a href="/videos/local" title="Analyze local MP4 files from your computer">
                <FileVideo />
                Local files
              </a>
            </Button>
            {canEdit && (
              <Button
                variant={editMode ? "default" : "outline"}
                size="sm"
                className={cn(!editMode && "bg-card/70")}
                onClick={() => {
                  setEditMode(!editMode);
                  setSelected(new Set());
                }}
              >
                {editMode ? "Done" : "Select"}
              </Button>
            )}
          </>
        }
      />

      {/* Folder tabs, rendered from the API so archive folders show up too */}
      {folders.length > 0 && (
        <Tabs value={activeTab} onValueChange={selectTab}>
          <div className="-mx-5 overflow-x-auto px-5 lg:mx-0 lg:px-0">
            <TabsList className="w-full min-w-max">
              {folders.map((f) => (
                <TabsTrigger key={f.path} value={f.path} className="px-4">
                  {folderLabel(f.name)}
                  <span className="text-xs font-medium opacity-75">{f.count}</span>
                </TabsTrigger>
              ))}
            </TabsList>
          </div>
        </Tabs>
      )}

      {/* Find controls — "my car was hit around 3pm Tuesday" */}
      {!isRecent && (
        <div className="flex flex-wrap items-center gap-3">
          <ToggleGroup
            type="single"
            variant="outline"
            size="sm"
            value={reasonFilter}
            onValueChange={(v) => v && setReasonFilter(v as ReasonFilter)}
            aria-label="Filter by reason"
            className="flex-wrap"
          >
            {REASON_FILTERS.map((f) => (
              <ToggleGroupItem key={f} value={f} className="rounded-full px-4">
                {f}
              </ToggleGroupItem>
            ))}
          </ToggleGroup>
          <Popover open={dateOpen} onOpenChange={setDateOpen}>
            <PopoverTrigger asChild>
              <Button variant="outline" size="sm" className="rounded-full" aria-label="Show events up to a date">
                <CalendarDays />
                {before ? `Up to ${parseYMD(before).toLocaleDateString(undefined, { month: "short", day: "numeric", year: "numeric" })}` : "Any date"}
              </Button>
            </PopoverTrigger>
            <PopoverContent className="w-auto p-0" align="start">
              <Calendar
                mode="single"
                selected={before ? parseYMD(before) : undefined}
                onSelect={(d) => {
                  setBefore(d ? toYMD(d) : "");
                  setDateOpen(false);
                }}
                disabled={{ after: new Date() }}
              />
              {before && (
                <div className="border-t border-border p-2">
                  <Button
                    variant="ghost"
                    size="sm"
                    className="w-full"
                    onClick={() => {
                      setBefore("");
                      setDateOpen(false);
                    }}
                  >
                    Clear date
                  </Button>
                </div>
              )}
            </PopoverContent>
          </Popover>
          {!canEdit && (
            <p className="w-full text-sm text-muted-foreground">
              Switch the device to Edit mode to delete or pin clips.
            </p>
          )}
        </div>
      )}

      {/* Events */}
      {isRecent ? (
        <ul className="grid grid-cols-1 gap-2 lg:grid-cols-2">
          {sessions.map((s) => (
            <li key={s.session} className="min-w-0">
              <a
                href={`/videos/${activeTab}/${s.session}`}
                className="flex items-center gap-3 rounded-2xl bg-card p-2.5 ring-1 ring-border transition-colors hover:bg-section/40 focus-visible:ring-3 focus-visible:ring-ring/50 focus-visible:outline-none"
                style={{ contentVisibility: "auto", containIntrinsicSize: "88px" }}
              >
                <Thumb
                  failed={thumbFailed.has(s.session)}
                  src={sessionThumbnailURL(activeTab, s.session)}
                  onError={() => markThumbFailed(s.session)}
                />
                <span className="min-w-0 flex-1">
                  <span className="block truncate text-base font-bold text-foreground">{formatDate(s.timestamp)}</span>
                  <span className="block truncate text-sm text-muted-foreground">
                    {s.cameras?.length || 0} cameras · {s.session}
                  </span>
                </span>
                <ChevronRight className="mr-1 size-5 shrink-0 text-muted-foreground" />
              </a>
            </li>
          ))}
        </ul>
      ) : (
        <div className="space-y-5">
          {eventGroups.map(([day, dayEvents]) => (
            <section key={day} aria-label={day}>
              <h2 className="mb-2 px-1 text-sm font-bold text-muted-foreground">{day}</h2>
              <ul className="grid grid-cols-1 gap-2 lg:grid-cols-2">
                {dayEvents.map((ev) => {
                  const cams = Object.keys(ev.camera_videos ?? {}).length;
                  const encrypted = Object.values(ev.encrypted_videos ?? {}).some(Boolean);
                  const isSelected = selected.has(ev.name);
                  return (
                    <li
                      key={ev.name}
                      className={cn(
                        "flex min-w-0 items-center gap-2 rounded-2xl bg-card p-2.5 pr-1.5 ring-1 ring-border",
                        isSelected && "ring-2 ring-primary",
                      )}
                      style={{ contentVisibility: "auto", containIntrinsicSize: "88px" }}
                    >
                      {editMode && (
                        <Checkbox
                          checked={isSelected}
                          onCheckedChange={() => toggleSelected(ev.name)}
                          aria-label={`Select ${ev.name}`}
                          className="ml-1 size-5"
                        />
                      )}
                      <a
                        href={`/videos/${activeTab}/${ev.name}`}
                        className="flex min-w-0 flex-1 items-center gap-3 rounded-xl focus-visible:ring-3 focus-visible:ring-ring/50 focus-visible:outline-none"
                      >
                        <Thumb
                          failed={thumbFailed.has(ev.name)}
                          src={api.thumbnailURL(activeTab, ev.name)}
                          onError={() => markThumbFailed(ev.name)}
                        />
                        <span className="min-w-0 flex-1">
                          <span className="block truncate text-base font-bold text-foreground" title={ev.reason}>
                            {formatTime(ev.datetime) ?? ev.name}
                            {ev.reason && ` · ${formatEventReason(ev.reason)}`}
                          </span>
                          <span className="block truncate text-sm text-muted-foreground">
                            {[ev.city, cams ? `${cams} cams` : null, formatMegabytes(ev.size_mb)]
                              .filter(Boolean)
                              .join(" · ")}
                          </span>
                          {(ev.kept || encrypted) && (
                            <span className="mt-1 flex gap-1.5">
                              {ev.kept && (
                                <Badge variant="outline" title="Pinned — cleanup will skip this event">
                                  <Star className="fill-current" />
                                  Pinned
                                </Badge>
                              )}
                              {encrypted && (
                                <Badge variant="secondary" title="Tesla encrypted one or more cameras">
                                  <Lock />
                                  Encrypted
                                </Badge>
                              )}
                            </span>
                          )}
                        </span>
                      </a>
                      <div className="flex shrink-0 items-center">
                        {editMode && (
                          <Button
                            variant="ghost"
                            size="icon"
                            onClick={() => toggleKeep(ev.name)}
                            aria-label={ev.kept ? "Unpin from cleanup" : "Pin against cleanup"}
                            title={ev.kept ? "Unpin from cleanup" : "Pin against cleanup"}
                          >
                            <Star className={cn(ev.kept && "fill-current")} />
                          </Button>
                        )}
                        {/* Downloading is a read, so it stays available in Present mode */}
                        <Button asChild variant="ghost" size="icon" title="Download ZIP">
                          <a href={api.downloadEventURL(activeTab, ev.name)} aria-label={`Download ${ev.name} as ZIP`}>
                            <Download />
                          </a>
                        </Button>
                        {editMode && (
                          <Button
                            variant="ghost"
                            size="icon"
                            onClick={() => handleDelete(ev.name)}
                            disabled={deleting === ev.name}
                            aria-label={`Delete ${ev.name}`}
                            title="Delete"
                            className="text-destructive hover:bg-destructive/12 hover:text-destructive"
                          >
                            <Trash2 />
                          </Button>
                        )}
                      </div>
                    </li>
                  );
                })}
              </ul>
            </section>
          ))}
        </div>
      )}

      {loadingEvents && events.length === 0 && sessions.length === 0 && <RowSkeletons />}

      {loadError && !loadingEvents && (
        <Alert variant="destructive">
          <TriangleAlert />
          <AlertTitle>Couldn&apos;t reach the device</AlertTitle>
          <AlertDescription>This is not an empty folder; the list just didn&apos;t load.</AlertDescription>
          <AlertAction>
            <Button
              size="sm"
              onClick={() => {
                setLoadError(false);
                if (folders.length) loadEvents(activeTab, 0);
                else {
                  setLoading(true);
                  loadFolders();
                }
              }}
            >
              Retry
            </Button>
          </AlertAction>
        </Alert>
      )}

      {!loadError &&
        visibleEvents.length === 0 &&
        sessions.length === 0 &&
        !loadingEvents && (
          <Card className="items-center gap-2 px-6 py-10 text-center">
            <Video className="size-8 text-muted-foreground" />
            <p className="text-base font-semibold text-foreground">
              {/* Archive folders live on the Pi, not the TeslaCam drive, so an
                  empty one says nothing about the mount — claiming otherwise
                  sends the user hunting a drive fault that isn't there. */}
              {teslacamPath === "" && !activeTab.startsWith("archive/")
                ? "TeslaCam drive not mounted"
                : events.length > 0
                  ? "No events match this filter"
                  : `No events in ${folderLabel(activeTab)} yet`}
            </p>
            <p className="max-w-sm text-sm text-muted-foreground">
              {teslacamPath === "" && !activeTab.startsWith("archive/")
                ? "Nothing to list until the drive is mounted."
                : events.length > 0
                  ? "Try another reason, or clear the date."
                  : "Events show up here as soon as the car saves them."}
            </p>
          </Card>
        )}

      <div ref={sentinelRef} className="h-4" />

      {loadingMore && <RowSkeletons count={2} />}

      {editMode && selected.size > 0 && (
        <div className="sticky bottom-4 flex justify-center">
          <Button
            variant="destructive"
            size="lg"
            onClick={deleteSelected}
            disabled={bulkBusy}
            className="shadow-lg"
          >
            <Trash2 />
            {bulkBusy ? "Deleting…" : `Delete ${selected.size} selected`}
          </Button>
        </div>
      )}
    </div>
  );
}

function folderLabel(name: string): string {
  const base = name.split("/").pop() ?? name;
  return base.replace(/Clips$/, "") || base;
}

function parseDate(ts: string): Date | null {
  if (!ts) return null;
  const d = new Date(ts.includes("T") || !ts.includes(" ") ? ts : ts.replace(" ", "T"));
  return Number.isNaN(d.getTime()) ? null : d;
}

function formatTime(ts: string): string | null {
  const d = parseDate(ts);
  return d ? d.toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit" }) : null;
}

// Events arrive newest first; group them under a plain day heading so "what
// happened on Tuesday" is a glance, not a read of every timestamp.
function groupByDay(list: VideoEvent[]): [string, VideoEvent[]][] {
  const groups = new Map<string, VideoEvent[]>();
  for (const ev of list) {
    const d = parseDate(ev.datetime);
    const key = d
      ? d.toLocaleDateString(undefined, { weekday: "long", day: "numeric", month: "long" })
      : "Unknown date";
    const arr = groups.get(key);
    if (arr) arr.push(ev);
    else groups.set(key, [ev]);
  }
  return [...groups.entries()];
}

function RowSkeletons({ count = 4 }: { count?: number }) {
  return (
    <div className="grid gap-2 lg:grid-cols-2" aria-hidden>
      {Array.from({ length: count }, (_, i) => (
        <Skeleton key={i} className="h-[76px] rounded-2xl" />
      ))}
    </div>
  );
}

function Thumb({ failed, src, onError }: { failed: boolean; src: string; onError: () => void }) {
  return (
    <span className="block aspect-video w-24 shrink-0 overflow-hidden rounded-xl bg-muted sm:w-28">
      {failed ? (
        <ThumbPlaceholder />
      ) : (
        <img src={src} alt="" className="h-full w-full object-cover" loading="lazy" onError={onError} />
      )}
    </span>
  );
}

// Keeps the row's shape when a thumbnail 404s — hiding the <img> collapsed it.
function ThumbPlaceholder() {
  return (
    <span className="flex h-full w-full items-center justify-center text-muted-foreground">
      <Camera className="size-6" />
    </span>
  );
}

// The API takes the cutoff as a local YYYY-MM-DD string, as the old date input gave it.
function toYMD(d: Date) {
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
}

function parseYMD(s: string) {
  const [y, m, d] = s.split("-").map(Number);
  return new Date(y, m - 1, d);
}
