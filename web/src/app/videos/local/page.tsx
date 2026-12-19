"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { DashcamMP4, findSeiAtTime, downloadCsv } from "@/lib/sei-parser";
import type { SeiFrame, SeiMetadata } from "@/lib/sei-parser";
import ArgusHUD from "@/components/ArgusHUD";
import { ChevronLeft, CircleAlert, Download, Upload } from "lucide-react";
import PageHeader from "@/components/PageHeader";
import { Alert, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import { cn } from "@/lib/utils";

interface LocalFile {
  name: string;
  url: string;
  frames: SeiFrame[];
}

export default function LocalAnalysisPage() {
  const [files, setFiles] = useState<LocalFile[]>([]);
  const [active, setActive] = useState<LocalFile | null>(null);
  const [currentSei, setCurrentSei] = useState<SeiMetadata | null>(null);
  const [parsing, setParsing] = useState(false);
  const [parseError, setParseError] = useState<string | null>(null);
  const [isDragging, setIsDragging] = useState(false);
  const videoRef = useRef<HTMLVideoElement>(null);
  const inputRef = useRef<HTMLInputElement>(null);

  // Track the current blob URLs in a ref so the unmount cleanup can revoke them.
  // Without this, navigating away while files are loaded leaks every object URL
  // (and the full MP4 it pins in memory) for the lifetime of the tab.
  const filesRef = useRef<LocalFile[]>([]);
  useEffect(() => {
    filesRef.current = files;
  }, [files]);
  useEffect(
    () => () => {
      filesRef.current.forEach((f) => URL.revokeObjectURL(f.url));
    },
    [],
  );

  const processFiles = useCallback(async (rawFiles: File[]) => {
    const mp4Files = rawFiles.filter((f) => f.name.toLowerCase().endsWith(".mp4"));
    if (mp4Files.length === 0) return;

    setParsing(true);
    setParseError(null);

    const results: LocalFile[] = [];
    for (const file of mp4Files) {
      try {
        const buffer = await file.arrayBuffer();
        const frames = new DashcamMP4(buffer).parseFrames();
        results.push({ name: file.name, url: URL.createObjectURL(file), frames });
      } catch {
        // skip unparseable files
      }
    }

    if (results.length === 0) {
      setParseError("No parseable MP4 files found.");
      setParsing(false);
      return;
    }

    setFiles((prev) => { prev.forEach((f) => URL.revokeObjectURL(f.url)); return results; });
    setActive(results[0]);
    setCurrentSei(null);
    setParsing(false);
  }, []);

  const onDrop = useCallback((e: React.DragEvent) => {
    e.preventDefault();
    setIsDragging(false);
    processFiles(Array.from(e.dataTransfer.files));
  }, [processFiles]);

  const onFileInput = useCallback((e: React.ChangeEvent<HTMLInputElement>) => {
    processFiles(Array.from(e.target.files ?? []));
    e.target.value = "";
  }, [processFiles]);

  const onTimeUpdate = useCallback(() => {
    const v = videoRef.current;
    if (!v || !active) return;
    setCurrentSei(findSeiAtTime(active.frames, v.currentTime));
  }, [active]);

  if (active) {
    const seiCount = active.frames.filter((f) => f.sei).length;
    return (
      <div className="w-full space-y-5 p-5 lg:p-8">
        <PageHeader
          title="Local files"
          description={<span className="block truncate">{active.name}</span>}
          actions={
            <>
              <Button
                variant="outline"
                size="sm"
                className="bg-card/70"
                onClick={() => { files.forEach((f) => URL.revokeObjectURL(f.url)); setFiles([]); setActive(null); setCurrentSei(null); }}
              >
                <ChevronLeft />
                Load different files
              </Button>
              {seiCount > 0 && (
                <Button
                  variant="outline"
                  size="sm"
                  className="bg-card/70"
                  onClick={() => downloadCsv(active.frames, active.name.replace(/\.mp4$/i, "") + ".csv")}
                >
                  <Download />
                  Export CSV ({seiCount} frames)
                </Button>
              )}
            </>
          }
        />

        <div className="relative overflow-hidden rounded-2xl bg-black" style={{ aspectRatio: "16/9" }}>
          <video
            ref={videoRef}
            src={active.url}
            className="h-full w-full object-contain"
            controls
            onTimeUpdate={onTimeUpdate}
            playsInline
          />
          <ArgusHUD sei={currentSei} visible={seiCount > 0} />
        </div>

        {files.length > 1 && (
          <ToggleGroup
            type="single"
            variant="outline"
            spacing={2}
            value={active.name}
            onValueChange={(name) => {
              const f = files.find((x) => x.name === name);
              if (f) { setActive(f); setCurrentSei(null); }
            }}
            className="flex-wrap"
            aria-label="Loaded files"
          >
            {files.map((f) => (
              <ToggleGroupItem key={f.name} value={f.name} className="max-w-full truncate px-3.5">
                {f.name}
              </ToggleGroupItem>
            ))}
          </ToggleGroup>
        )}
      </div>
    );
  }

  return (
    <div className="w-full space-y-5 p-5 lg:p-8">
      <PageHeader
        title="Local files"
        description="Analyze dashcam MP4 files directly from your computer — no upload required."
        actions={
          <Button asChild variant="outline" size="sm" className="bg-card/70">
            <a href="/videos">
              <ChevronLeft />
              Videos
            </a>
          </Button>
        }
      />

      <Card
        className={cn(
          "cursor-pointer items-center gap-3 border-2 border-dashed px-6 py-12 text-center ring-0 transition-colors",
          isDragging ? "border-primary bg-section" : "border-input hover:border-primary",
        )}
        onClick={() => inputRef.current?.click()}
        onDragOver={(e) => { e.preventDefault(); setIsDragging(true); }}
        onDragLeave={() => setIsDragging(false)}
        onDrop={onDrop}
      >
        <input ref={inputRef} type="file" accept=".mp4" multiple className="sr-only" tabIndex={-1} onChange={onFileInput} />
        {parsing ? (
          <div className="flex w-full max-w-xs flex-col items-center gap-3" aria-busy="true">
            <Skeleton className="h-2 w-full rounded-full" />
            <span className="text-base text-muted-foreground">Parsing files…</span>
          </div>
        ) : (
          <>
            <Upload className="size-9 text-muted-foreground" />
            <p className="text-base font-semibold text-foreground">Drop MP4 files here</p>
            <Button
              onClick={(e) => { e.stopPropagation(); inputRef.current?.click(); }}
            >
              Choose files
            </Button>
          </>
        )}
      </Card>

      {parseError && (
        <Alert variant="destructive">
          <CircleAlert />
          <AlertTitle>{parseError}</AlertTitle>
        </Alert>
      )}

      <p className="max-w-[65ch] text-sm text-muted-foreground">
        Files are processed entirely in your browser. Nothing is uploaded.
        SEI telemetry (speed, gear, GPS, etc.) is shown as a live HUD overlay.
      </p>
    </div>
  );
}
