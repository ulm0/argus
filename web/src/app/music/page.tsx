"use client";

import { useEffect, useState, useCallback, useRef } from "react";
import * as api from "@/lib/api";
import type { FileInfo, DirInfo } from "@/lib/types";
import { useFeatureGuard } from "@/hooks/useFeatureGuard";
import { useToast } from "@/components/Toast";
import EditModeBanner from "@/components/EditModeBanner";
import MusicUploader from "@/components/MusicUploader";
import { useConfirm } from "@/components/ConfirmDialog";
import { Ban, ChevronRight, Folder, FolderPlus, FolderOpen, Music2, Pause, Pencil, Play, Search, Trash2 } from "lucide-react";
import PageHeader from "@/components/PageHeader";
import { Button } from "@/components/ui/button";
import { Card, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Progress } from "@/components/ui/progress";
import { Skeleton } from "@/components/ui/skeleton";
import { cn } from "@/lib/utils";

function formatBytes(bytes: number): string {
  if (bytes === 0) return "0 B";
  const k = 1024;
  const sizes = ["B", "KB", "MB", "GB"];
  const i = Math.floor(Math.log(bytes) / Math.log(k));
  return `${(bytes / Math.pow(k, i)).toFixed(1)} ${sizes[i]}`;
}

export default function MusicPage() {
  const { available, loading: featureLoading } = useFeatureGuard("music_available");
  const { showToast } = useToast();
  const confirm = useConfirm();
  const [dirs, setDirs] = useState<DirInfo[]>([]);
  const [files, setFiles] = useState<FileInfo[]>([]);
  const [currentPath, setCurrentPath] = useState("");
  const [totalBytes, setTotalBytes] = useState(0);
  const [freeBytes, setFreeBytes] = useState(0);
  const [usedBytes, setUsedBytes] = useState(0);
  const [loading, setLoading] = useState(true);
  const [playing, setPlaying] = useState<string | null>(null);
  const [showMkdir, setShowMkdir] = useState(false);
  const [newDirName, setNewDirName] = useState("");
  const [renaming, setRenaming] = useState<string | null>(null);
  const [newName, setNewName] = useState("");
  const [query, setQuery] = useState("");

  const audioRef = useRef<HTMLAudioElement | null>(null);

  const loadDir = useCallback(
    async (path: string) => {
      setLoading(true);
      try {
        const res = await api.listFiles(path);
        setDirs(res.dirs || []);
        setFiles(res.files || []);
        setCurrentPath(res.current_path || path);
        setTotalBytes(res.total_bytes);
        setFreeBytes(res.free_bytes);
        setUsedBytes(res.used_bytes);
      } catch {
        showToast("Failed to load directory", false);
      } finally {
        setLoading(false);
      }
    },
    [showToast],
  );

  useEffect(() => {
    loadDir("");
  }, [loadDir]);

  // Stop any in-progress playback when the page unmounts, otherwise the audio
  // keeps playing after the user navigates away with no UI left to stop it.
  useEffect(
    () => () => {
      audioRef.current?.pause();
      audioRef.current = null;
    },
    [],
  );

  const navigate = (path: string) => {
    setPlaying(null);
    if (audioRef.current) {
      audioRef.current.pause();
      audioRef.current = null;
    }
    setQuery("");
    loadDir(path);
  };

  const breadcrumbs = currentPath ? currentPath.split("/").filter(Boolean) : [];

  const handlePlay = (filePath: string) => {
    if (audioRef.current) {
      audioRef.current.pause();
      audioRef.current = null;
    }
    if (playing === filePath) {
      setPlaying(null);
      return;
    }
    const audio = new Audio(api.playURL(filePath));
    audio.onended = () => setPlaying(null);
    // A missing or unplayable file otherwise leaves the pause icon stuck forever.
    audio.onerror = () => setPlaying(null);
    audio.play().catch((err: Error) => {
      // Starting another preview pauses this element, which rejects its pending
      // play() with AbortError — expected, and the new track already owns the
      // playing state, so neither the toast nor the reset must fire.
      if (err.name === "AbortError") return;
      setPlaying(null);
      showToast("Playback failed", false);
    });
    audioRef.current = audio;
    setPlaying(filePath);
  };

  const handleDeleteFile = async (filePath: string) => {
    if (!(await confirm(`Delete this file?`, { destructive: true, confirmLabel: "Delete" }))) return;
    try {
      await api.deleteFile(filePath);
      showToast("Deleted");
      await loadDir(currentPath);
    } catch (e) {
      showToast(e instanceof Error ? e.message : "Delete failed", false);
    }
  };

  const handleDeleteDir = async (dirPath: string) => {
    if (!(await confirm(`Delete this folder and all contents?`, { destructive: true, confirmLabel: "Delete" }))) return;
    try {
      await api.deleteDir(dirPath);
      showToast("Deleted");
      await loadDir(currentPath);
    } catch (e) {
      showToast(e instanceof Error ? e.message : "Delete failed", false);
    }
  };

  const handleMkdir = async () => {
    if (!newDirName.trim()) return;
    try {
      await api.mkdir(currentPath, newDirName.trim());
      showToast("Folder created");
      setNewDirName("");
      setShowMkdir(false);
      await loadDir(currentPath);
    } catch (e) {
      showToast(e instanceof Error ? e.message : "Failed", false);
    }
  };

  const handleRename = async (source: string) => {
    if (!newName.trim()) {
      setRenaming(null);
      return;
    }
    try {
      await api.moveFile(source, currentPath, newName.trim());
      showToast("Renamed");
      setRenaming(null);
      await loadDir(currentPath);
    } catch (e) {
      showToast(e instanceof Error ? e.message : "Failed", false);
    }
  };

  const isAudio = (name: string) => /\.(mp3|wav|flac|aac|ogg|m4a|wma)$/i.test(name);
  const usedPercent = totalBytes > 0 ? (usedBytes / totalBytes) * 100 : 0;

  if (!featureLoading && !available) {
    return (
      <div className="w-full space-y-5 p-5 lg:p-8">
        <PageHeader title="Music" />
        <Card className="items-center gap-3 px-6 py-10 text-center">
          <Ban className="size-8 text-muted-foreground" />
          <CardTitle>Music is disabled</CardTitle>
          <p className="max-w-sm text-[15px] text-muted-foreground">
            The Music partition is not enabled. Set <code className="rounded-md bg-muted px-1">music_enabled: true</code> in your <code className="rounded-md bg-muted px-1">config.yaml</code> and restart Argus.
          </p>
        </Card>
      </div>
    );
  }

  const q = query.trim().toLowerCase();
  const visibleDirs = q ? dirs.filter((d) => d.name.toLowerCase().includes(q)) : dirs;
  const visibleFiles = q ? files.filter((f) => f.name.toLowerCase().includes(q)) : files;

  return (
    <div className="w-full space-y-5 p-5 lg:p-8">
      <PageHeader
        title="Music"
        description="Songs the car plays from USB."
      />

      <EditModeBanner />

      {/* Storage Usage */}
      {totalBytes > 0 && (
        <Card size="sm" className="gap-2.5 px-5">
          <div className="flex items-baseline justify-between gap-3 text-[15px]">
            <span className="font-semibold text-foreground">{formatBytes(usedBytes)} used of {formatBytes(totalBytes)}</span>
            <span className="text-sm text-muted-foreground">{formatBytes(freeBytes)} free</span>
          </div>
          <Progress
            value={usedPercent}
            className={cn(
              usedPercent > 90
                ? "*:data-[slot=progress-indicator]:bg-destructive"
                : usedPercent > 70 && "*:data-[slot=progress-indicator]:bg-warning",
            )}
          />
        </Card>
      )}

      {/* Upload */}
      <Card className="gap-4 px-5">
        <CardTitle>Upload</CardTitle>
        <MusicUploader currentPath={currentPath} onUploadComplete={() => loadDir(currentPath)} />
      </Card>

      <Card className="gap-0 py-0">
        {/* Breadcrumbs + folder actions */}
        <div className="flex flex-wrap items-center gap-2 border-b border-border p-3">
          <nav aria-label="Folder" className="flex min-w-0 flex-1 flex-wrap items-center">
            <Button variant="ghost" size="sm" onClick={() => navigate("")} className="text-link">
              <FolderOpen />
              Music
            </Button>
            {breadcrumbs.map((seg, i) => {
              const path = breadcrumbs.slice(0, i + 1).join("/");
              return (
                <span key={path} className="flex min-w-0 items-center">
                  <ChevronRight aria-hidden className="size-4 shrink-0 text-muted-foreground" />
                  <Button variant="ghost" size="sm" onClick={() => navigate(path)} className="min-w-0 text-link">
                    <span className="truncate">{seg}</span>
                  </Button>
                </span>
              );
            })}
          </nav>
          <Button variant="outline" size="sm" onClick={() => setShowMkdir(!showMkdir)}>
            <FolderPlus />
            New Folder
          </Button>
        </div>

        {showMkdir && (
          <div className="flex flex-wrap gap-2 border-b border-border p-3">
            <Input type="text" placeholder="Folder name" aria-label="Folder name" value={newDirName} onChange={(e) => setNewDirName(e.target.value)} onKeyDown={(e) => e.key === "Enter" && handleMkdir()} autoFocus className="min-w-40 flex-1" />
            <Button onClick={handleMkdir}>Create</Button>
            <Button variant="ghost" onClick={() => { setShowMkdir(false); setNewDirName(""); }}>Cancel</Button>
          </div>
        )}

        <div className="border-b border-border p-3">
          <div className="relative">
            <Search className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground" />
            <Input
              type="search"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder="Filter this folder"
              aria-label="Filter this folder"
              className="pl-9"
            />
          </div>
        </div>

        {/* File List */}
        {loading ? (
          <div className="space-y-2 p-3" aria-busy>
            {Array.from({ length: 5 }, (_, i) => (
              <Skeleton key={i} className="h-11 rounded-xl" />
            ))}
          </div>
        ) : visibleDirs.length === 0 && visibleFiles.length === 0 ? (
          <div className="flex flex-col items-center gap-2 px-6 py-12 text-center">
            <Music2 className="size-8 text-muted-foreground" />
            <p className="text-base font-semibold text-foreground">
              {dirs.length === 0 && files.length === 0 ? "Empty directory" : "Nothing matches that filter"}
            </p>
          </div>
        ) : (
          <ul className="divide-y divide-border">
            {visibleDirs.map((d) => (
              <li key={d.path} className="flex items-center gap-2 py-1.5 pr-1.5 pl-2">
                <Button variant="ghost" onClick={() => navigate(d.path)} className="min-w-0 flex-1 justify-start gap-3 px-2 text-left text-link">
                  <Folder className="size-5 shrink-0 fill-section text-section-foreground" />
                  <span className="truncate">{d.name}</span>
                </Button>
                <Button variant="ghost" size="icon" onClick={() => handleDeleteDir(d.path)} aria-label={`Delete folder ${d.name}`} title={`Delete folder ${d.name}`} className="text-destructive hover:bg-destructive/12 hover:text-destructive">
                  <Trash2 />
                </Button>
              </li>
            ))}
            {visibleFiles.map((f) => {
              const isPlaying = playing === f.path;
              return (
                <li key={f.path} className="flex items-center gap-2 py-1.5 pr-1.5 pl-4">
                  <div className="flex min-w-0 flex-1 items-center gap-3">
                    <Music2 className="size-5 shrink-0 text-muted-foreground" />
                    {renaming === f.path ? (
                      <Input type="text" aria-label={`New name for ${f.name}`} value={newName} onChange={(e) => setNewName(e.target.value)} onKeyDown={(e) => { if (e.key === "Enter") handleRename(f.path); if (e.key === "Escape") setRenaming(null); }} onBlur={() => handleRename(f.path)} autoFocus className="h-9 min-w-0 flex-1" />
                    ) : (
                      <span className="min-w-0 flex-1">
                        <span className="block truncate text-[15px] font-medium text-foreground" title={f.name}>{f.name}</span>
                        <span className="block text-xs text-muted-foreground">{formatBytes(f.size)}</span>
                      </span>
                    )}
                  </div>
                  <div className="flex shrink-0 items-center">
                    {isAudio(f.name) && (
                      <Button variant={isPlaying ? "default" : "ghost"} size="icon" onClick={() => handlePlay(f.path)} aria-label={isPlaying ? `Stop ${f.name}` : `Play ${f.name}`} title={isPlaying ? `Stop ${f.name}` : `Play ${f.name}`}>
                        {isPlaying ? <Pause className="fill-current" /> : <Play className="fill-current" />}
                      </Button>
                    )}
                    <Button variant="ghost" size="icon" onClick={() => { setRenaming(f.path); setNewName(f.name); }} aria-label={`Rename ${f.name}`} title={`Rename ${f.name}`}>
                      <Pencil />
                    </Button>
                    <Button variant="ghost" size="icon" onClick={() => handleDeleteFile(f.path)} aria-label={`Delete ${f.name}`} title={`Delete ${f.name}`} className="text-destructive hover:bg-destructive/12 hover:text-destructive">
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
