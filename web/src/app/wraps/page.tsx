"use client";

import { useEffect, useState, useCallback } from "react";
import * as api from "@/lib/api";
import type { WrapFile } from "@/lib/types";
import { useFeatureGuard } from "@/hooks/useFeatureGuard";
import { useToast } from "@/components/Toast";
import EditModeBanner from "@/components/EditModeBanner";
import { useConfirm } from "@/components/ConfirmDialog";
import { Ban, Download, ImageOff, Trash2, Upload } from "lucide-react";
import PageHeader from "@/components/PageHeader";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardDescription, CardTitle } from "@/components/ui/card";
import { Progress } from "@/components/ui/progress";
import { Skeleton } from "@/components/ui/skeleton";
import { cn } from "@/lib/utils";

function formatBytes(bytes: number): string {
  if (bytes === 0) return "0 B";
  const k = 1024;
  const sizes = ["B", "KB", "MB"];
  const i = Math.floor(Math.log(bytes) / Math.log(k));
  return `${(bytes / Math.pow(k, i)).toFixed(1)} ${sizes[i]}`;
}

export default function WrapsPage() {
  const { available, loading: featureLoading } = useFeatureGuard("wraps_available");
  const { showToast } = useToast();
  const confirm = useConfirm();
  const [wraps, setWraps] = useState<WrapFile[]>([]);
  const [maxCount, setMaxCount] = useState(10);
  const [maxSize, setMaxSize] = useState(1024 * 1024);
  const [loading, setLoading] = useState(true);
  const [uploading, setUploading] = useState(false);
  const [uploadDone, setUploadDone] = useState(0);
  const [uploadTotal, setUploadTotal] = useState(0);
  const [uploadResults, setUploadResults] = useState<{ name: string; error?: string }[]>([]);
  const [dragOver, setDragOver] = useState(false);

  const loadWraps = useCallback(async () => {
    try {
      const res = await api.getWraps();
      setWraps(res.wraps || []);
      setMaxCount(res.max_count);
      setMaxSize(res.max_size);
    } catch {
      showToast("Failed to load wraps", false);
    } finally {
      setLoading(false);
    }
  }, [showToast]);

  useEffect(() => {
    loadWraps();
  }, [loadWraps]);

  // Every file gets its own verdict: a single oversized PNG used to abort the
  // whole batch, so nothing landed and the toast never said which file was at fault.
  const handleUpload = async (fileList: FileList | File[]) => {
    const all = Array.from(fileList);
    if (!all.length || uploading) return;

    // Non-PNGs are set aside before the limit is applied: dropping a folder that
    // holds one stray file used to push the batch over maxCount and abort every
    // upload, including the PNGs that would have fit.
    const results: { name: string; error?: string }[] = [];
    const files: File[] = [];
    for (const f of all) {
      if (f.name.toLowerCase().endsWith(".png")) files.push(f);
      else results.push({ name: f.name, error: "Skipped — not a PNG" });
    }
    const skipped = results.length;

    if (!files.length) {
      setUploadResults(results);
      showToast("No PNG files in selection", false);
      return;
    }
    if (wraps.length + files.length > maxCount) {
      showToast(`Maximum ${maxCount} wraps allowed`, false);
      return;
    }

    setUploading(true);
    setUploadResults(results);
    setUploadDone(0);
    setUploadTotal(files.length);
    for (const file of files) {
      if (file.size > maxSize) {
        results.push({ name: file.name, error: `Exceeds ${formatBytes(maxSize)}` });
      } else {
        try {
          await api.uploadWrap(file);
          results.push({ name: file.name });
        } catch (e) {
          results.push({ name: file.name, error: e instanceof Error ? e.message : "Upload failed" });
        }
      }
      setUploadResults([...results]);
      setUploadDone(results.length - skipped);
    }
    setUploading(false);
    const failed = results.filter((r) => r.error).length - skipped;
    const parts = [`${files.length - failed} uploaded`];
    if (failed) parts.push(`${failed} failed`);
    if (skipped) parts.push(`${skipped} skipped`);
    showToast(parts.join(", "), failed === 0);
    await loadWraps();
  };

  const handleDelete = async (partition: string, filename: string) => {
    if (!(await confirm(`Delete "${filename}"?`, { destructive: true, confirmLabel: "Delete" }))) return;
    try {
      await api.deleteWrap(partition, filename);
      showToast("Wrap deleted");
      await loadWraps();
    } catch (e) {
      showToast(e instanceof Error ? e.message : "Delete failed", false);
    }
  };

  if (loading) {
    return (
      <div className="w-full space-y-5 p-5 lg:p-8" aria-busy>
        <PageHeader title="Wraps" />
        <Skeleton className="h-52 rounded-2xl" />
        <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-4">
          {Array.from({ length: 4 }, (_, i) => (
            <Skeleton key={i} className="aspect-[4/5] rounded-2xl" />
          ))}
        </div>
      </div>
    );
  }

  if (!featureLoading && !available) {
    return (
      <div className="w-full space-y-5 p-5 lg:p-8">
        <PageHeader title="Wraps" />
        <Card className="items-center gap-3 px-6 py-10 text-center">
          <Ban className="size-8 text-muted-foreground" />
          <CardTitle>Custom wraps are disabled</CardTitle>
          <p className="max-w-sm text-[15px] text-muted-foreground">
            Wraps are not enabled. Set <code className="rounded-md bg-muted px-1">wraps_enabled: true</code> (and <code className="rounded-md bg-muted px-1">part2_enabled: true</code>) in your <code className="rounded-md bg-muted px-1">config.yaml</code> and restart Argus.
          </p>
        </Card>
      </div>
    );
  }

  return (
    <div className="w-full space-y-5 p-5 lg:p-8">
      <PageHeader
        title="Wraps"
        description="Custom paint for the car's 3D model."
        actions={
          <Badge variant="secondary" className="h-8 bg-card/70 px-3 text-sm">
            {wraps.length} / {maxCount}
          </Badge>
        }
      />

      <EditModeBanner />

      {/* Upload Zone */}
      <Card className="gap-4 px-5">
        <div className="space-y-1">
          <CardTitle>Upload</CardTitle>
          <CardDescription className="text-[15px]">
            PNG only &middot; 512&ndash;1024px &middot; Max {formatBytes(maxSize)} per file &middot; Up to {maxCount} total
          </CardDescription>
        </div>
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
            Drop PNG files here or click to browse
          </p>
          <input
            type="file"
            multiple
            accept=".png"
            className="sr-only"
            onChange={(e) => {
              if (e.target.files) handleUpload(e.target.files);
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

      {/* Thumbnail Grid */}
      {wraps.length === 0 ? (
        <Card className="items-center gap-2 px-6 py-10 text-center">
          <ImageOff className="size-8 text-muted-foreground" />
          <p className="text-base font-semibold text-foreground">No custom wraps uploaded yet.</p>
        </Card>
      ) : (
        <ul className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-4">
          {wraps.map((w) => (
            <li key={`${w.partition_key}-${w.filename}`} className="min-w-0">
              <Card className="gap-0 py-0">
                <div className="aspect-square bg-muted">
                  <img src={api.wrapThumbnailURL(w.partition_key, w.filename)} alt={w.filename} className="h-full w-full object-contain p-3" loading="lazy" />
                </div>
                <div className="flex items-center gap-1 py-2 pr-1.5 pl-3">
                  <div className="min-w-0 flex-1">
                    <p className="truncate text-sm font-bold text-foreground" title={w.filename}>{w.filename}</p>
                    <p className="truncate text-xs text-muted-foreground">{w.size_str} &middot; {w.width}&times;{w.height}</p>
                  </div>
                  <Button asChild variant="ghost" size="icon-sm">
                    <a
                      href={api.downloadWrapURL(w.partition_key, w.filename)}
                      aria-label={`Download ${w.filename}`}
                      title={`Download ${w.filename}`}
                    >
                      <Download />
                    </a>
                  </Button>
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    onClick={() => handleDelete(w.partition_key, w.filename)}
                    aria-label={`Delete ${w.filename}`}
                    title={`Delete ${w.filename}`}
                    className="text-destructive hover:bg-destructive/12 hover:text-destructive"
                  >
                    <Trash2 />
                  </Button>
                </div>
              </Card>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
