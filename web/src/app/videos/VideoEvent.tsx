"use client";

import { useEffect, useState, useCallback } from "react";
import * as api from "@/lib/api";
import type { AppStatus, CameraName, VideoEvent } from "@/lib/types";
import DashcamPlayer from "@/components/DashcamPlayer";
import { useToast } from "@/components/Toast";
import { useConfirm } from "@/components/ConfirmDialog";
import { ChevronLeft, CircleAlert, MapPin, SkipBack, SkipForward, Trash2 } from "lucide-react";
import PageHeader from "@/components/PageHeader";
import { Alert, AlertAction, AlertTitle } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { cameraFromIndex, formatEventReason } from "@/lib/eventReason";
import { formatMegabytes } from "@/lib/format";

interface Props {
  folder: string;
  event: string;
}

// Archive folders are two path segments ("archive/SavedClips"), so each has to
// be encoded on its own or the slash turns into %2F and the route breaks.
function folderHref(folder: string): string {
  return folder.split("/").map(encodeURIComponent).join("/");
}

export default function VideoEventPage({ folder, event }: Props) {
  const { showToast } = useToast();
  const confirm = useConfirm();
  const [details, setDetails] = useState<VideoEvent | null>(null);
  const [appStatus, setAppStatus] = useState<AppStatus | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [deleted, setDeleted] = useState(false);

  // ?clip=&t= carries a position to another device or across a reload.
  const [initialPos] = useState(() => {
    if (typeof window === "undefined") return {};
    const q = new URLSearchParams(window.location.search);
    const clip = q.get("clip");
    const t = q.get("t");
    return {
      clip: clip !== null && Number.isFinite(Number(clip)) ? Number(clip) : undefined,
      t: t !== null && Number.isFinite(Number(t)) ? Number(t) : undefined,
    };
  });

  const handlePosition = useCallback((clip: number, t: number) => {
    const q = new URLSearchParams(window.location.search);
    q.set("clip", String(clip));
    q.set("t", t.toFixed(1));
    window.history.replaceState(null, "", `${window.location.pathname}?${q}`);
  }, []);

  useEffect(() => {
    setLoading(true);
    setError(null);
    Promise.all([api.getEvent(folder, event), api.getStatus()])
      .then(([eventData, statusData]) => {
        setDetails(eventData);
        setAppStatus(statusData);
      })
      .catch((e) => setError(e instanceof Error ? e.message : "Failed to load event"))
      .finally(() => setLoading(false));
  }, [folder, event]);

  const handleDelete = useCallback(async () => {
    if (!(await confirm(`Delete event "${event}"?`, { destructive: true, confirmLabel: "Delete" }))) return;
    try {
      await api.deleteEvent(folder, event);
      setDeleted(true);
    } catch (e) {
      showToast(e instanceof Error ? e.message : "Delete failed", false);
    }
  }, [folder, event, showToast, confirm]);

  if (deleted) {
    return (
      <div className="w-full space-y-5 p-5 lg:p-8">
        <PageHeader title="Event deleted" description={event} actions={<BackLink />} />
        <Card className="items-center gap-3 px-6 py-10 text-center">
          <Trash2 className="size-8 text-muted-foreground" />
          <p className="text-base font-semibold text-foreground">Event deleted.</p>
          <Button asChild>
            <a href="/videos">Back to Videos</a>
          </Button>
        </Card>
      </div>
    );
  }

  if (loading) {
    return (
      <div className="w-full space-y-5 p-5 lg:p-8" aria-busy="true">
        <PageHeader title={<Skeleton className="h-10 w-56 bg-card/60" />} actions={<BackLink />} />
        <Skeleton className="aspect-video w-full rounded-2xl" />
        <Skeleton className="h-12 w-full rounded-2xl" />
      </div>
    );
  }

  if (error || !details) {
    return (
      <div className="w-full space-y-5 p-5 lg:p-8">
        <PageHeader title="Event" description={event} actions={<BackLink />} />
        <Alert variant="destructive">
          <CircleAlert />
          <AlertTitle>{error ?? "Event not found"}</AlertTitle>
          <AlertAction>
            <Button asChild size="sm" variant="outline">
              <a href="/videos">Back to Videos</a>
            </Button>
          </AlertAction>
        </Alert>
      </div>
    );
  }

  const meta = [
    details.datetime ? formatDate(details.datetime) : null,
    details.city || null,
    formatMegabytes(details.size_mb),
  ].filter(Boolean);

  return (
    <div className="w-full space-y-5 p-5 lg:p-8">
      <PageHeader
        title={
          <span title={details.reason || undefined}>
            {details.reason ? formatEventReason(details.reason) : event}
          </span>
        }
        description={meta.join(" · ")}
        actions={<BackLink href={`/videos/${folderHref(folder)}`} label={folder} />}
      />

      {/* Neighbours come from the event payload — the backend knows the
          folder order, so the browser no longer pages through it. */}
      {(details.prev || details.next ||
        (details.est_lat !== undefined && details.est_lon !== undefined)) && (
        <div className="flex flex-wrap items-center gap-2">
          {details.est_lat !== undefined && details.est_lon !== undefined && (
            // Plain text, not a map link: the Pi's AP has no internet. For an
            // encrypted or corrupt clip this is the only location evidence.
            <Badge variant="secondary" className="font-mono" title="Estimated position">
              <MapPin />
              {details.est_lat.toFixed(5)}, {details.est_lon.toFixed(5)}
            </Badge>
          )}
          <div className="ml-auto flex flex-wrap gap-2">
            {details.prev && (
              <NeighbourLink
                href={`/videos/${folderHref(folder)}/${encodeURIComponent(details.prev)}`}
                title="Go to previous event"
                name={details.prev}
                thumb={api.thumbnailURL(folder, details.prev)}
                dir="prev"
              />
            )}
            {details.next && (
              <NeighbourLink
                href={`/videos/${folderHref(folder)}/${encodeURIComponent(details.next)}`}
                title="Go to next event"
                name={details.next}
                thumb={api.thumbnailURL(folder, details.next)}
                dir="next"
              />
            )}
          </div>
        </div>
      )}

      {/* Player */}
      <div className="overflow-hidden rounded-2xl">
        <DashcamPlayer
          event={details}
          streamUrlFn={(file) => api.streamURL(`${folder}/${event}/${file}`)}
          telemetryUrlFn={(file) => api.telemetryURL(`${folder}/${event}/${file}`)}
          downloadUrlFn={(file) => api.downloadURL(`${folder}/${event}/${file}`)}
          exportUrlFn={(file, start, end) =>
            api.exportURL(`${folder}/${event}/${file}`, start, end)
          }
          thumbnailUrlFn={(cam) => api.thumbnailURL(folder, event, cam)}
          downloadZipUrl={api.downloadEventURL(folder, event)}
          initialCamera={cameraFromIndex(details.camera) as CameraName | undefined}
          initialClipIndex={initialPos.clip}
          initialTime={initialPos.t}
          onPositionChange={handlePosition}
          onDelete={appStatus?.mode === "edit" ? handleDelete : undefined}
        />
      </div>
    </div>
  );
}

function BackLink({ href = "/videos", label = "Videos" }: { href?: string; label?: string }) {
  return (
    <Button asChild variant="outline" size="sm" className="bg-card/70">
      <a href={href}>
        <ChevronLeft />
        {label}
      </a>
    </Button>
  );
}

function NeighbourLink({
  href,
  title,
  name,
  thumb,
  dir,
}: {
  href: string;
  title: string;
  name: string;
  thumb: string;
  dir: "prev" | "next";
}) {
  const Icon = dir === "prev" ? SkipBack : SkipForward;
  return (
    <Button asChild variant="outline" className="h-auto gap-2 p-1.5 px-2">
      <a href={href} title={title}>
        {dir === "prev" && <Icon />}
        {/* eslint-disable-next-line @next/next/no-img-element */}
        <img
          src={thumb}
          alt=""
          className="h-9 w-16 rounded-lg bg-muted object-cover"
          loading="lazy"
          onError={(e) => {
            (e.currentTarget as HTMLImageElement).style.display = "none";
          }}
        />
        <span className="max-w-[11rem] truncate text-sm font-semibold">{name}</span>
        {dir === "next" && <Icon />}
      </a>
    </Button>
  );
}

function formatDate(ts: string): string {
  if (!ts) return "";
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
