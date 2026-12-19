"use client";

import { useCallback, useRef, useState } from "react";
import { formatBytes } from "./FileSize";
import { Check, CloudUpload, Loader2, TriangleAlert, X } from "lucide-react";
import { Alert, AlertAction, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Progress } from "@/components/ui/progress";
import { cn } from "@/lib/utils";

type FileStatus = "pending" | "uploading" | "complete" | "error";

interface QueuedFile {
  id: string;
  file: File;
  relativePath: string;
  status: FileStatus;
  progress: number;
  error?: string;
  uploadId?: string;
}

interface MusicUploaderProps {
  uploadUrl?: string;
  chunkSizeMB?: number;
  currentPath?: string;
  onUploadComplete?: () => void;
}

let fileIdCounter = 0;

// Same set the music browser treats as playable (isAudio in app/music/page.tsx).
// The server stores whatever it is given, so without this a dropped album folder
// pushes cover art, .DS_Store and PDFs over the car's slow link. Deliberately
// permissive — a stray file costs less than a rejected track.
const AUDIO_RE = /\.(mp3|wav|flac|aac|ogg|m4a|wma)$/i;

export default function MusicUploader({
  uploadUrl = "/api/music/upload-chunk",
  chunkSizeMB = 2,
  currentPath = "",
  onUploadComplete,
}: MusicUploaderProps) {
  const [queue, setQueue] = useState<QueuedFile[]>([]);
  const [isDragOver, setIsDragOver] = useState(false);
  const [isUploading, setIsUploading] = useState(false);
  const [skipped, setSkipped] = useState<string[]>([]);
  const abortRef = useRef<AbortController | null>(null);

  const chunkSize = chunkSizeMB * 1024 * 1024;

  const enqueueFiles = useCallback(
    (files: File[], basePath = "") => {
      setSkipped(files.filter((f) => !AUDIO_RE.test(f.name)).map((f) => f.name));
      const newItems: QueuedFile[] = files
        .filter((f) => AUDIO_RE.test(f.name))
        .map((file) => ({
          id: `file-${++fileIdCounter}`,
          file,
          relativePath: basePath
            ? `${basePath}/${file.webkitRelativePath || file.name}`
            : file.name,
          status: "pending" as FileStatus,
          progress: 0,
        }));
      setQueue((prev) => [...prev, ...newItems]);
    },
    [],
  );

  const handleDrop = useCallback(
    async (e: React.DragEvent) => {
      e.preventDefault();
      setIsDragOver(false);

      const items = e.dataTransfer.items;
      const files: File[] = [];

      async function traverseEntry(entry: FileSystemEntry, path: string) {
        if (entry.isFile) {
          const fileEntry = entry as FileSystemFileEntry;
          const file = await new Promise<File>((resolve, reject) =>
            fileEntry.file(resolve, reject),
          );
          Object.defineProperty(file, "webkitRelativePath", {
            value: path ? `${path}/${entry.name}` : entry.name,
            writable: false,
          });
          files.push(file);
        } else if (entry.isDirectory) {
          const dirEntry = entry as FileSystemDirectoryEntry;
          const reader = dirEntry.createReader();
          const entries: FileSystemEntry[] = [];
          let batch: FileSystemEntry[];
          do {
            batch = await new Promise<FileSystemEntry[]>((resolve, reject) =>
              reader.readEntries(resolve, reject),
            );
            entries.push(...batch);
          } while (batch.length > 0);
          for (const child of entries) {
            await traverseEntry(child, path ? `${path}/${entry.name}` : entry.name);
          }
        }
      }

      if (items) {
        const entries: FileSystemEntry[] = [];
        for (let i = 0; i < items.length; i++) {
          const entry = items[i].webkitGetAsEntry?.();
          if (entry) entries.push(entry);
        }
        for (const entry of entries) {
          await traverseEntry(entry, "");
        }
        enqueueFiles(files);
      }
    },
    [enqueueFiles],
  );

  const handleFileInput = useCallback(
    (e: React.ChangeEvent<HTMLInputElement>) => {
      const fileList = e.target.files;
      if (!fileList) return;
      enqueueFiles(Array.from(fileList));
      e.target.value = "";
    },
    [enqueueFiles],
  );

  const uploadFile = async (item: QueuedFile, signal: AbortSignal): Promise<void> => {
    const totalChunks = Math.max(1, Math.ceil(item.file.size / chunkSize));
    let uploadId = "";

    for (let i = 0; i < totalChunks; i++) {
      if (signal.aborted) throw new DOMException("Aborted", "AbortError");

      const start = i * chunkSize;
      const end = Math.min(start + chunkSize, item.file.size);
      const blob = item.file.slice(start, end);

      const fd = new FormData();
      fd.append("chunk", blob);
      fd.append("filename", item.relativePath.split("/").pop() || item.file.name);
      fd.append("path", currentPath ? `${currentPath}/${dirPart(item.relativePath)}` : dirPart(item.relativePath));
      fd.append("chunk_index", String(i));
      fd.append("total_chunks", String(totalChunks));
      if (uploadId) fd.append("upload_id", uploadId);

      // One retry: the server keeps received chunks for 24h keyed by upload_id,
      // so a dropped chunk on flaky car WiFi resumes instead of restarting.
      let data: { upload_id?: string } | null = null;
      for (let attempt = 0; attempt < 2 && !data; attempt++) {
        try {
          const res = await fetch(uploadUrl, { method: "POST", body: fd, signal });
          if (!res.ok) throw new Error((await res.text()) || res.statusText);
          data = await res.json();
        } catch (err) {
          if (attempt === 1 || (err as Error).name === "AbortError") throw err;
        }
      }
      if (!uploadId && data?.upload_id) {
        uploadId = data.upload_id;
      }

      const progress = Math.round(((i + 1) / totalChunks) * 100);
      setQueue((prev) =>
        prev.map((q) =>
          q.id === item.id ? { ...q, progress, uploadId: uploadId || q.uploadId } : q,
        ),
      );
    }
  };

  const startUpload = useCallback(async () => {
    const pending = queue.filter((q) => q.status === "pending");
    if (pending.length === 0) return;

    setIsUploading(true);
    const controller = new AbortController();
    abortRef.current = controller;

    for (const item of pending) {
      if (controller.signal.aborted) break;

      setQueue((prev) =>
        prev.map((q) => (q.id === item.id ? { ...q, status: "uploading" } : q)),
      );

      try {
        await uploadFile(item, controller.signal);
        setQueue((prev) =>
          prev.map((q) =>
            q.id === item.id ? { ...q, status: "complete", progress: 100 } : q,
          ),
        );
      } catch (err) {
        if ((err as Error).name === "AbortError") break;
        setQueue((prev) =>
          prev.map((q) =>
            q.id === item.id
              ? { ...q, status: "error", error: (err as Error).message }
              : q,
          ),
        );
      }
    }

    setIsUploading(false);
    abortRef.current = null;
    onUploadComplete?.();
  }, [queue, chunkSize, uploadUrl, currentPath, onUploadComplete]);

  const cancelUpload = useCallback(() => {
    abortRef.current?.abort();
  }, []);

  const clearCompleted = useCallback(() => {
    setQueue((prev) => prev.filter((q) => q.status !== "complete"));
  }, []);

  const removeItem = useCallback((id: string) => {
    setQueue((prev) => prev.filter((q) => q.id !== id));
  }, []);

  const pendingCount = queue.filter((q) => q.status === "pending").length;
  const completedCount = queue.filter((q) => q.status === "complete").length;

  return (
    <div className="w-full space-y-4">
      {/* Drop zone */}
      <label
        onDragOver={(e) => {
          e.preventDefault();
          setIsDragOver(true);
        }}
        onDragLeave={() => setIsDragOver(false)}
        onDrop={handleDrop}
        className={cn(
          "flex cursor-pointer flex-col items-center justify-center gap-1 rounded-xl border-2 border-dashed px-4 py-8 text-center transition-colors focus-within:ring-3 focus-within:ring-ring/50",
          isDragOver ? "border-primary bg-section" : "border-input bg-muted/50 hover:bg-section/50",
        )}
      >
        <span className="mb-1 flex size-11 items-center justify-center rounded-xl bg-section text-section-foreground">
          <CloudUpload className="size-5" />
        </span>
        <p className="text-[15px] font-semibold text-foreground">
          Drop files or folders here
        </p>
        <p className="text-sm text-muted-foreground">
          or click to browse &middot; audio files only &middot; Chunk size: {chunkSizeMB} MB
        </p>
        <input
          type="file"
          multiple
          onChange={handleFileInput}
          className="sr-only"
        />
      </label>

      {/* Skipped files — named, so a missing track is visible rather than silent */}
      {skipped.length > 0 && (
        <Alert variant="warning">
          <TriangleAlert />
          <AlertTitle>
            Skipped {skipped.length} non-audio file{skipped.length !== 1 ? "s" : ""}
          </AlertTitle>
          <AlertDescription>
            <ul className="space-y-0.5">
              {skipped.map((name) => (
                <li key={name} className="truncate">
                  {name}
                </li>
              ))}
            </ul>
          </AlertDescription>
          <AlertAction>
            <Button variant="ghost" size="sm" onClick={() => setSkipped([])}>
              Dismiss
            </Button>
          </AlertAction>
        </Alert>
      )}

      {/* Action buttons */}
      {queue.length > 0 && (
        <div className="flex flex-wrap items-center gap-2">
          {pendingCount > 0 && !isUploading && (
            <Button onClick={startUpload}>
              Upload {pendingCount} file{pendingCount !== 1 ? "s" : ""}
            </Button>
          )}
          {isUploading && (
            <Button variant="destructive" onClick={cancelUpload}>
              Cancel
            </Button>
          )}
          {completedCount > 0 && (
            <Button variant="outline" onClick={clearCompleted}>
              Clear completed
            </Button>
          )}
        </div>
      )}

      {/* File queue */}
      {queue.length > 0 && (
        <ul className="divide-y divide-border overflow-hidden rounded-xl ring-1 ring-border">
          {queue.map((item) => (
            <li
              key={item.id}
              className="flex items-center gap-3 bg-card py-2.5 pr-1.5 pl-3"
            >
              <StatusIcon status={item.status} />
              <div className="min-w-0 flex-1">
                <p className="truncate text-[15px] font-medium text-foreground">
                  {item.relativePath}
                </p>
                <p className="text-xs text-muted-foreground">
                  {formatBytes(item.file.size)}
                  {item.error && (
                    <span className="ml-2 text-destructive">{item.error}</span>
                  )}
                </p>
                {item.status === "uploading" && (
                  <Progress value={item.progress} className="mt-1.5" />
                )}
              </div>
              {item.status !== "uploading" && (
                <Button
                  variant="ghost"
                  size="icon-sm"
                  onClick={() => removeItem(item.id)}
                  aria-label="Remove"
                >
                  <X />
                </Button>
              )}
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

function StatusIcon({ status }: { status: FileStatus }) {
  const base = "flex size-7 shrink-0 items-center justify-center rounded-full";
  switch (status) {
    case "pending":
      return (
        <span className={cn(base, "bg-muted")}>
          <span className="size-2 rounded-full bg-muted-foreground" />
        </span>
      );
    case "uploading":
      return (
        <span className={cn(base, "bg-section text-section-foreground")}>
          <Loader2 className="size-4 animate-spin" />
        </span>
      );
    case "complete":
      return (
        <span className={cn(base, "bg-success/12 text-success")}>
          <Check className="size-4" strokeWidth={3} />
        </span>
      );
    case "error":
      return (
        <span className={cn(base, "bg-destructive/12 text-destructive")}>
          <X className="size-4" strokeWidth={3} />
        </span>
      );
  }
}

function dirPart(relativePath: string): string {
  const parts = relativePath.split("/");
  return parts.length > 1 ? parts.slice(0, -1).join("/") : "";
}
