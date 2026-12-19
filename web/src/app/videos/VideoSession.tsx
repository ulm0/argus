"use client";

import { useEffect, useState } from "react";
import * as api from "@/lib/api";
import type { VideoEvent } from "@/lib/types";
import DashcamPlayer from "@/components/DashcamPlayer";
import { formatMegabytes } from "@/lib/format";
import { ChevronLeft, CircleAlert } from "lucide-react";
import PageHeader from "@/components/PageHeader";
import { Alert, AlertAction, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";

interface Props {
  folder: string;
  session: string;
}

export default function VideoSessionPage({ folder, session }: Props) {
  const [details, setDetails] = useState<VideoEvent | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    setLoading(true);
    setError(null);
    api.getSessionDetail(folder, session)
      .then(setDetails)
      .catch((e) => setError(e instanceof Error ? e.message : "Failed to load session"))
      .finally(() => setLoading(false));
  }, [folder, session]);

  const back = (
    <Button asChild variant="outline" size="sm" className="bg-card/70">
      <a href={`/videos/${folder.split("/").map(encodeURIComponent).join("/")}`}>
        <ChevronLeft />
        {folder}
      </a>
    </Button>
  );

  if (loading) {
    return (
      <div className="w-full space-y-5 p-5 lg:p-8" aria-busy="true">
        <PageHeader title="Recent drive" description={session} actions={back} />
        <Skeleton className="aspect-video w-full rounded-2xl" />
        <Skeleton className="h-12 w-full rounded-2xl" />
      </div>
    );
  }

  if (error || !details) {
    return (
      <div className="w-full space-y-5 p-5 lg:p-8">
        <PageHeader title="Recent drive" description={session} actions={back} />
        <Alert variant="destructive">
          <CircleAlert />
          <AlertTitle>{error ?? "Session not found"}</AlertTitle>
          <AlertAction>
            <Button asChild size="sm" variant="outline">
              <a href="/videos">Back to Videos</a>
            </Button>
          </AlertAction>
        </Alert>
      </div>
    );
  }

  return (
    <div className="w-full space-y-5 p-5 lg:p-8">
      <PageHeader
        title={details.datetime ? formatDate(details.datetime) : session}
        description={
          <span title={`${details.size_mb.toFixed(1)} MB`}>
            {session} · {formatMegabytes(details.size_mb)}
          </span>
        }
        actions={back}
      />

      {/* Player */}
      <div className="overflow-hidden rounded-2xl">
        <DashcamPlayer
          event={details}
          streamUrlFn={(file) => api.streamURL(`${folder}/${file}`)}
          telemetryUrlFn={(file) => api.telemetryURL(`${folder}/${file}`)}
          downloadUrlFn={(file) => api.downloadURL(`${folder}/${file}`)}
        />
      </div>
    </div>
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
