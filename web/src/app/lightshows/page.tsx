"use client";

import { useEffect, useState, useCallback, useRef } from "react";
import * as api from "@/lib/api";
import type { LightShow } from "@/lib/types";
import { useFeatureGuard } from "@/hooks/useFeatureGuard";
import { useToast } from "@/components/Toast";
import EditModeBanner from "@/components/EditModeBanner";
import { useConfirm } from "@/components/ConfirmDialog";
import { Ban, Download, Pause, Play, Search, Trash2, Upload } from "lucide-react";
import PageHeader from "@/components/PageHeader";
import { Button } from "@/components/ui/button";
import { Card, CardDescription, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Badge } from "@/components/ui/badge";
import { Progress } from "@/components/ui/progress";
import { Skeleton } from "@/components/ui/skeleton";
import { cn } from "@/lib/utils";

// The API returns on-disk partition keys; users know the partitions by purpose.
const PARTITION_LABELS: Record<string, string> = {
  part1: "Dashcam",
  part2: "Light Show",
  part3: "Music",
};

export default function LightshowsPage() {
  const { available, loading: featureLoading } = useFeatureGuard("shows_available");
  const { showToast } = useToast();
  const confirm = useConfirm();
  const [shows, setShows] = useState<LightShow[]>([]);
  const [loading, setLoading] = useState(true);
  const [uploading, setUploading] = useState(false);
  const [uploadDone, setUploadDone] = useState(0);
  const [uploadTotal, setUploadTotal] = useState(0);
  const [uploadResults, setUploadResults] = useState<{ name: string; error?: string }[]>([]);
  const [dragOver, setDragOver] = useState(false);
  const [playing, setPlaying] = useState<string | null>(null);
  const [query, setQuery] = useState("");

  const audioRef = useRef<HTMLAudioElement | null>(null);

  const loadShows = useCallback(async () => {
    try {
      const res = await api.getShows();
      setShows(res.shows || []);
    } catch {
      showToast("Failed to load light shows", false);
    } finally {
      setLoading(false);
    }
  }, [showToast]);

  useEffect(() => {
    loadShows();
  }, [loadShows]);

  // Stop any in-progress playback when the page unmounts, otherwise the audio
  // keeps playing after the user navigates away with no UI left to stop it.
  useEffect(
    () => () => {
      audioRef.current?.pause();
      audioRef.current = null;
    },
    [],
  );

  // Per-file try/catch: one rejected fseq must not abandon the rest of the batch,
  // and the user needs to know which file the device refused.
  const handleUpload = async (fileList: FileList | File[]) => {
    const files = Array.from(fileList);
    if (!files.length || uploading) return;
    setUploading(true);
    setUploadResults([]);
    setUploadDone(0);
    setUploadTotal(files.length);
    const results: { name: string; error?: string }[] = [];
    for (const file of files) {
      try {
        await api.uploadShow(file);
        results.push({ name: file.name });
      } catch (e) {
        results.push({ name: file.name, error: e instanceof Error ? e.message : "Upload failed" });
      }
      setUploadResults([...results]);
      setUploadDone(results.length);
    }
    setUploading(false);
    const failed = results.filter((r) => r.error).length;
    showToast(
      failed
        ? `${results.length - failed} uploaded, ${failed} failed`
        : `Uploaded ${results.length} file(s)`,
      failed === 0,
    );
    await loadShows();
  };

  const handleDelete = async (partition: string, baseName: string) => {
    if (!(await confirm(`Delete "${baseName}" and all associated files?`, { destructive: true, confirmLabel: "Delete" })))
      return;
    try {
      await api.deleteShow(partition, baseName);
      showToast("Light show deleted");
      await loadShows();
    } catch (e) {
      showToast(e instanceof Error ? e.message : "Delete failed", false);
    }
  };

  const handlePlayAudio = (partition: string, filename: string) => {
    const key = `${partition}/${filename}`;
    if (audioRef.current) {
      audioRef.current.pause();
      audioRef.current = null;
    }
    if (playing === key) {
      setPlaying(null);
      return;
    }
    const audio = new Audio(api.playShowURL(partition, filename));
    audio.onended = () => setPlaying(null);
    // A missing or unplayable file otherwise leaves the pause icon stuck forever.
    audio.onerror = () => setPlaying(null);
    audio.play().catch(() => {
      setPlaying(null);
      showToast("Playback failed", false);
    });
    audioRef.current = audio;
    setPlaying(key);
  };

  if (loading) {
    return (
      <div className="w-full space-y-5 p-5 lg:p-8" aria-busy>
        <PageHeader title="Light shows" />
        <Skeleton className="h-44 rounded-2xl" />
        <Skeleton className="h-64 rounded-2xl" />
      </div>
    );
  }

  if (!featureLoading && !available) {
    return (
      <div className="w-full space-y-5 p-5 lg:p-8">
        <PageHeader title="Light shows" />
        <Card className="items-center gap-3 px-6 py-10 text-center">
          <Ban className="size-8 text-muted-foreground" />
          <CardTitle>Light shows are disabled</CardTitle>
          <p className="max-w-sm text-[15px] text-muted-foreground">
            Light shows are not enabled. Set <code className="rounded-md bg-muted px-1">lightshow_enabled: true</code> (and <code className="rounded-md bg-muted px-1">part2_enabled: true</code>) in your <code className="rounded-md bg-muted px-1">config.yaml</code> and restart Argus.
          </p>
        </Card>
      </div>
    );
  }

  const q = query.trim().toLowerCase();
  const visibleShows = q
    ? shows.filter((s) => s.base_name.toLowerCase().includes(q))
    : shows;

  return (
    <div className="w-full space-y-5 p-5 lg:p-8">
      <PageHeader
        title="Light shows"
        description={`${shows.length} ${shows.length === 1 ? "show" : "shows"} on the drive`}
      />

      <EditModeBanner />

      {/* Upload Zone */}
      <Card className="gap-4 px-5">
        <CardTitle>Upload</CardTitle>
        <label
          onDragOver={(e) => { e.preventDefault(); if (!uploading) setDragOver(true); }}
          onDragLeave={() => setDragOver(false)}
          onDrop={(e) => {
            e.preventDefault();
            setDragOver(false);
            if (!uploading) handleUpload(e.dataTransfer.files);
          }}
          className={cn(
            "flex cursor-pointer flex-col items-center gap-1 rounded-xl border-2 border-dashed px-4 py-8 text-center transition-colors focus-within:ring-3 focus-within:ring-ring/50",
            dragOver ? "border-primary bg-section" : "border-input bg-muted/50 hover:bg-section/50",
            uploading && "pointer-events-none opacity-60",
          )}
        >
          <span className="mb-1 flex size-11 items-center justify-center rounded-xl bg-section text-section-foreground">
            <Upload className="size-5" />
          </span>
          <p className="text-[15px] font-semibold text-foreground">
            Drop files here or click to browse
          </p>
          <p className="text-sm text-muted-foreground">.fseq, .mp3, .wav, .zip</p>
          <input
            type="file"
            multiple
            accept=".fseq,.mp3,.wav,.zip"
            className="sr-only"
            onChange={(e) => {
              if (e.target.files) handleUpload(e.target.files);
              // Without this, re-picking the same file fires no change event.
              e.target.value = "";
            }}
          />
        </label>
        {(uploading || uploadResults.length > 0) && (
          <div className="space-y-2">
            {uploading && (
              <div className="space-y-1.5">
                <p className="text-sm font-medium text-foreground">
                  Uploading {Math.min(uploadDone + 1, uploadTotal)}/{uploadTotal}
                </p>
                <Progress value={uploadTotal ? (uploadDone / uploadTotal) * 100 : 0} />
              </div>
            )}
            {uploadResults.map((r) => (
              <p
                key={r.name}
                className={cn("truncate text-sm", r.error ? "text-destructive" : "text-success")}
              >
                {r.name} — {r.error ?? "uploaded"}
              </p>
            ))}
          </div>
        )}
      </Card>

      {/* Show List */}
      <Card className="gap-4 px-5">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <CardTitle>Shows ({shows.length})</CardTitle>
          <div className="relative w-full sm:w-64">
            <Search className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground" />
            <Input
              type="search"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder="Filter shows"
              aria-label="Filter shows"
              className="pl-9"
            />
          </div>
        </div>
        {visibleShows.length === 0 ? (
          <CardDescription className="text-[15px]">
            {shows.length === 0 ? "No light shows found." : "No shows match that filter."}
          </CardDescription>
        ) : (
          <ul className="-mx-2 divide-y divide-border">
            {visibleShows.map((s) => {
              const audioKey = s.audio_file ? `${s.partition_key}/${s.audio_file}` : null;
              const isPlaying = playing === audioKey;
              return (
                <li key={`${s.partition_key}-${s.base_name}`} className="flex items-center gap-3 px-2 py-3">
                  <div className="min-w-0 flex-1">
                    <h3 className="truncate text-base font-bold text-foreground" title={s.base_name}>
                      {s.base_name}
                    </h3>
                    <div className="mt-1 flex flex-wrap items-center gap-1.5">
                      {s.fseq_file && <Badge variant="secondary">FSEQ</Badge>}
                      {s.audio_file && <Badge variant="secondary">Audio</Badge>}
                      <span className="text-sm text-muted-foreground">
                        {PARTITION_LABELS[s.partition_key] ?? s.partition_key}
                      </span>
                    </div>
                  </div>
                  <div className="flex shrink-0 items-center">
                    {s.audio_file && (
                      <Button
                        variant={isPlaying ? "default" : "ghost"}
                        size="icon"
                        onClick={() => handlePlayAudio(s.partition_key, s.audio_file!)}
                        aria-label={isPlaying ? `Stop ${s.base_name}` : `Play ${s.base_name}`}
                        title={isPlaying ? `Stop ${s.base_name}` : `Play ${s.base_name}`}
                      >
                        {isPlaying ? <Pause className="fill-current" /> : <Play className="fill-current" />}
                      </Button>
                    )}
                    <Button asChild variant="ghost" size="icon">
                      <a
                        href={api.downloadShowURL(s.partition_key, s.base_name)}
                        aria-label={`Download ${s.base_name}`}
                        title={`Download ${s.base_name}`}
                      >
                        <Download />
                      </a>
                    </Button>
                    <Button
                      variant="ghost"
                      size="icon"
                      onClick={() => handleDelete(s.partition_key, s.base_name)}
                      aria-label={`Delete ${s.base_name}`}
                      title={`Delete ${s.base_name}`}
                      className="text-destructive hover:bg-destructive/12 hover:text-destructive"
                    >
                      <Trash2 />
                    </Button>
                  </div>
                </li>
              );
            })}
          </ul>
        )}
      </Card>
    </div>
  );
}
