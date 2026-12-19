"use client";

import { useEffect, useState, useCallback, useRef } from "react";
import * as api from "@/lib/api";
import type { ChimeGroup, Schedule } from "@/lib/types";
import { useFeatureGuard } from "@/hooks/useFeatureGuard";
import { useToast } from "@/components/Toast";
import EditModeBanner from "@/components/EditModeBanner";
import { useConfirm } from "@/components/ConfirmDialog";
import PageHeader from "@/components/PageHeader";
import { Alert, AlertAction, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardAction, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Skeleton } from "@/components/ui/skeleton";
import { Slider } from "@/components/ui/slider";
import { Switch } from "@/components/ui/switch";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import {
  BellOff,
  Check,
  Download,
  Pause,
  Pencil,
  Play,
  Plus,
  Trash2,
  TriangleAlert,
  Upload,
  X,
} from "lucide-react";
import { cn } from "@/lib/utils";

const LUFS_PRESETS = [
  { label: "Quiet (-20)", value: -20 },
  { label: "Normal (-14)", value: -14 },
  { label: "Loud (-9)", value: -9 },
];

// Go's time.Weekday: 0 = Sunday … 6 = Saturday. The scheduler compares raw ints.
const DAY_LABELS = ["Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"];

type UploadResult = { name: string; error?: string };

export default function ChimesPage() {
  const { available, loading: featureLoading } = useFeatureGuard("chimes_available");
  const { showToast } = useToast();
  const confirm = useConfirm();
  const [chimes, setChimes] = useState<string[]>([]);
  const [active, setActive] = useState("");
  const [activeExists, setActiveExists] = useState(false);
  const [randomMode, setRandomMode] = useState({ enabled: false, group_id: "" });

  const [groups, setGroups] = useState<ChimeGroup[]>([]);
  const [schedules, setSchedules] = useState<Schedule[]>([]);
  const [boombox, setBoombox] = useState<string[]>([]);
  const [boomboxMax, setBoomboxMax] = useState(5);

  const [normalize, setNormalize] = useState(false);
  const [targetLUFS, setTargetLUFS] = useState(-14);
  // uploadTarget stays set after a run so the result list keeps rendering under
  // the section it belongs to; `uploading` is what gates the drop zones.
  const [uploadTarget, setUploadTarget] = useState<"chimes" | "boombox" | null>(null);
  const [uploading, setUploading] = useState(false);
  const [uploadDone, setUploadDone] = useState(0);
  const [uploadTotal, setUploadTotal] = useState(0);
  const [uploadResults, setUploadResults] = useState<UploadResult[]>([]);
  const [dragOver, setDragOver] = useState<"chimes" | "boombox" | null>(null);
  const [playing, setPlaying] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState(false);
  const [query, setQuery] = useState("");

  const [newGroupName, setNewGroupName] = useState("");
  const [newGroupDesc, setNewGroupDesc] = useState("");
  const [showGroupForm, setShowGroupForm] = useState(false);
  const [editingGroup, setEditingGroup] = useState<string | null>(null);

  const [renaming, setRenaming] = useState<string | null>(null);
  const [newName, setNewName] = useState("");

  const [showScheduleForm, setShowScheduleForm] = useState(false);
  const [schedName, setSchedName] = useState("");
  const [schedChime, setSchedChime] = useState("");
  const [schedTime, setSchedTime] = useState("08:00");
  const [schedEnabled, setSchedEnabled] = useState(true);
  const [schedDays, setSchedDays] = useState<number[]>([0, 1, 2, 3, 4, 5, 6]);

  const audioRef = useRef<HTMLAudioElement | null>(null);
  const chimeInputRef = useRef<HTMLInputElement | null>(null);
  const boomboxInputRef = useRef<HTMLInputElement | null>(null);

  const loadAll = useCallback(async () => {
    try {
      const [chimeData, groupData, schedData, boomboxData] = await Promise.all([
        api.getChimes(),
        api.listGroups(),
        api.listSchedules(),
        api.getBoombox(),
      ]);
      setChimes(chimeData.chimes);
      setActive(chimeData.active);
      setActiveExists(chimeData.active_exists);
      setRandomMode(chimeData.random_mode);
      setGroups(groupData.groups);
      setSchedules(schedData.schedules || []);
      setBoombox(boomboxData.sounds || []);
      setBoomboxMax(boomboxData.max_playable);
      setLoadError(false);
    } catch {
      // Promise.all is all-or-nothing, so a failure leaves every list empty —
      // rendering that as an empty library invites duplicate uploads and
      // "the partition is gone" panic. Say the load failed instead.
      setLoadError(true);
      showToast("Failed to load chimes", false);
    } finally {
      setLoading(false);
    }
  }, [showToast]);

  useEffect(() => {
    loadAll();
  }, [loadAll]);

  // Stop any in-progress playback when the page unmounts, otherwise the audio
  // keeps playing after the user navigates away with no UI left to stop it.
  useEffect(
    () => () => {
      audioRef.current?.pause();
      audioRef.current = null;
    },
    [],
  );

  const handlePlay = (key: string, url: string) => {
    if (audioRef.current) {
      audioRef.current.pause();
      audioRef.current = null;
    }
    if (playing === key) {
      setPlaying(null);
      return;
    }
    const audio = new Audio(url);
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
    setPlaying(key);
  };

  // One file at a time, and a failure never abandons the rest of the batch:
  // uploads run through a slow server-side ffmpeg pass, so a mid-batch error
  // must not throw away the queue the user just picked.
  const runUploads = async (
    target: "chimes" | "boombox",
    files: File[],
    upload: (f: File) => Promise<unknown>,
  ) => {
    if (!files.length || uploading) return;
    setUploading(true);
    setUploadTarget(target);
    setUploadResults([]);
    setUploadDone(0);
    setUploadTotal(files.length);
    const results: UploadResult[] = [];
    for (const file of files) {
      try {
        await upload(file);
        results.push({ name: file.name });
      } catch (e) {
        results.push({
          name: file.name,
          error: e instanceof Error ? e.message : "Upload failed",
        });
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
    await loadAll();
  };

  const handleUpload = (files: FileList | File[]) =>
    runUploads("chimes", Array.from(files), (f) =>
      api.uploadChime(f, normalize, targetLUFS),
    );

  const handleBoomboxUpload = (files: FileList | File[]) =>
    runUploads("boombox", Array.from(files), api.uploadBoombox);

  const handleSetActive = async (filename: string) => {
    try {
      await api.setActiveChime(filename);
      showToast(`Active chime set to ${filename}`);
      await loadAll();
    } catch (e) {
      showToast(e instanceof Error ? e.message : "Failed", false);
    }
  };

  const handleDelete = async (filename: string) => {
    if (!(await confirm(`Delete "${filename}"?`, { destructive: true, confirmLabel: "Delete" }))) return;
    try {
      await api.deleteChime(filename);
      showToast("Chime deleted");
      await loadAll();
    } catch (e) {
      showToast(e instanceof Error ? e.message : "Delete failed", false);
    }
  };

  const handleRename = async (oldName: string) => {
    const next = newName.trim();
    setRenaming(null);
    if (!next || next === oldName) return;
    try {
      await api.renameChime(oldName, next);
      showToast("Renamed");
      await loadAll();
    } catch (e) {
      showToast(e instanceof Error ? e.message : "Rename failed", false);
    }
  };

  const handleDeleteBoombox = async (filename: string) => {
    if (!(await confirm(`Delete "${filename}"?`, { destructive: true, confirmLabel: "Delete" }))) return;
    try {
      await api.deleteBoombox(filename);
      showToast("Sound deleted");
      await loadAll();
    } catch (e) {
      showToast(e instanceof Error ? e.message : "Delete failed", false);
    }
  };

  const handleCreateGroup = async () => {
    if (!newGroupName.trim()) return;
    try {
      await api.createGroup(newGroupName, newGroupDesc, []);
      showToast("Group created");
      setNewGroupName("");
      setNewGroupDesc("");
      setShowGroupForm(false);
      const res = await api.listGroups();
      setGroups(res.groups);
    } catch (e) {
      showToast(e instanceof Error ? e.message : "Failed", false);
    }
  };

  const handleDeleteGroup = async (id: string) => {
    if (!(await confirm("Delete this group?", { destructive: true, confirmLabel: "Delete" }))) return;
    try {
      await api.deleteGroup(id);
      showToast("Group deleted");
      const res = await api.listGroups();
      setGroups(res.groups);
    } catch (e) {
      showToast(e instanceof Error ? e.message : "Failed", false);
    }
  };

  const handleToggleChimeInGroup = async (
    groupId: string,
    filename: string,
    isInGroup: boolean,
  ) => {
    try {
      if (isInGroup) {
        await api.removeChimeFromGroup(groupId, filename);
      } else {
        await api.addChimeToGroup(groupId, filename);
      }
      const res = await api.listGroups();
      setGroups(res.groups);
    } catch (e) {
      showToast(e instanceof Error ? e.message : "Failed", false);
    }
  };

  // Random mode is a no-op on the device without a group to draw from, so the
  // group is chosen here rather than left at whatever the config happened to hold.
  const applyRandomMode = async (enabled: boolean, groupId: string) => {
    try {
      await api.setRandomMode(enabled, groupId);
      const res = await api.getChimes();
      setRandomMode(res.random_mode);
      showToast(
        res.random_mode.enabled ? "Random mode enabled" : "Random mode disabled",
      );
    } catch (e) {
      showToast(e instanceof Error ? e.message : "Failed", false);
    }
  };

  const handleAddSchedule = async () => {
    if (!schedName || !schedChime || !schedDays.length) return;
    try {
      await api.addSchedule({
        chime_filename: schedChime,
        time: schedTime,
        type: "weekly",
        days: schedDays,
        enabled: schedEnabled,
        name: schedName,
      });
      showToast("Schedule created");
      setShowScheduleForm(false);
      setSchedName("");
      setSchedChime("");
      setSchedTime("08:00");
      setSchedDays([0, 1, 2, 3, 4, 5, 6]);
      await loadAll();
    } catch (e) {
      showToast(e instanceof Error ? e.message : "Failed", false);
    }
  };

  const handleToggleSchedule = async (id: string) => {
    try {
      await api.toggleSchedule(id);
      setSchedules((prev) =>
        prev.map((s) => (s.id === id ? { ...s, enabled: !s.enabled } : s)),
      );
    } catch (e) {
      showToast(e instanceof Error ? e.message : "Failed", false);
    }
  };

  const handleDeleteSchedule = async (id: string) => {
    if (!(await confirm("Delete this schedule?", { destructive: true, confirmLabel: "Delete" }))) return;
    try {
      await api.deleteSchedule(id);
      setSchedules((prev) => prev.filter((s) => s.id !== id));
      showToast("Schedule deleted");
    } catch (e) {
      showToast(e instanceof Error ? e.message : "Failed", false);
    }
  };

  if (loading) {
    return (
      <div className="w-full space-y-5 p-5 lg:p-8" aria-busy="true">
        <PageHeader title="Lock chimes" />
        <Skeleton className="h-36 rounded-2xl" />
        <Skeleton className="h-56 rounded-2xl" />
        <Skeleton className="h-72 rounded-2xl" />
      </div>
    );
  }

  if (!featureLoading && !available) {
    return (
      <div className="w-full space-y-5 p-5 lg:p-8">
        <PageHeader title="Lock chimes" />
        <Card className="items-center gap-3 px-6 py-10 text-center">
          <BellOff className="size-8 text-muted-foreground" />
          <h2 className="text-lg font-bold text-foreground">Chimes Disabled</h2>
          <p className="max-w-sm text-[15px] text-muted-foreground">
            Chimes are not enabled. Set <code className="rounded-md bg-muted px-1">chimes_enabled: true</code> (and <code className="rounded-md bg-muted px-1">part2_enabled: true</code>) in your <code className="rounded-md bg-muted px-1">config.yaml</code> and restart Argus.
          </p>
        </Card>
      </div>
    );
  }

  if (loadError) {
    return (
      <div className="w-full space-y-5 p-5 lg:p-8">
        <PageHeader title="Lock chimes" />
        <Alert variant="destructive">
          <TriangleAlert />
          <AlertTitle>Couldn&apos;t reach the device</AlertTitle>
          <AlertDescription>This is not an empty library.</AlertDescription>
          <AlertAction>
            <Button
              size="sm"
              variant="outline"
              onClick={() => {
                setLoading(true);
                loadAll();
              }}
            >
              Retry
            </Button>
          </AlertAction>
        </Alert>
      </div>
    );
  }

  const uploadStatus = (target: "chimes" | "boombox") =>
    uploadTarget === target ? (
      <div className="space-y-1.5" aria-live="polite">
        {uploading && (
          <p className="text-sm font-medium text-foreground">
            {target === "chimes"
              ? `Processing ${Math.min(uploadDone + 1, uploadTotal)}/${uploadTotal} on device — normalizing takes ~10s`
              : `Uploading ${Math.min(uploadDone + 1, uploadTotal)}/${uploadTotal}`}
          </p>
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
    ) : null;

  // A drop target with a real button inside: the button is what keyboard and
  // touch users reach, the dashed area is only there for a dragged file.
  const dropZone = (
    target: "chimes" | "boombox",
    label: string,
    inputRef: React.RefObject<HTMLInputElement | null>,
    onFiles: (files: FileList) => void,
  ) => (
    <div
      onDragOver={(e) => {
        e.preventDefault();
        if (!uploading) setDragOver(target);
      }}
      onDragLeave={() => setDragOver(null)}
      onDrop={(e) => {
        e.preventDefault();
        setDragOver(null);
        if (!uploading) onFiles(e.dataTransfer.files);
      }}
      className={cn(
        "flex flex-col items-center gap-3 rounded-2xl border-2 border-dashed px-5 py-7 text-center transition-colors",
        dragOver === target ? "border-primary bg-section" : "border-input bg-muted/50",
        uploading && "opacity-60",
      )}
    >
      <div>
        <p className="text-[15px] font-semibold text-foreground">{label}</p>
        <p className="text-sm text-muted-foreground">WAV, MP3, or OGG</p>
      </div>
      <Button variant="outline" disabled={uploading} onClick={() => inputRef.current?.click()}>
        <Upload />
        Choose files
      </Button>
      <input
        ref={inputRef}
        type="file"
        multiple
        accept=".wav,.mp3,.ogg"
        className="sr-only"
        tabIndex={-1}
        aria-hidden
        onChange={(e) => {
          if (e.target.files) onFiles(e.target.files);
          // Without this, re-picking the same file fires no change event.
          e.target.value = "";
        }}
      />
    </div>
  );

  const playButton = (key: string, name: string, url: string) => (
    <Button
      variant={playing === key ? "default" : "ghost"}
      size="icon-sm"
      onClick={() => handlePlay(key, url)}
      aria-label={playing === key ? `Stop ${name}` : `Play ${name}`}
      title={playing === key ? `Stop ${name}` : `Play ${name}`}
      className={cn(playing !== key && "text-muted-foreground")}
    >
      {playing === key ? <Pause /> : <Play />}
    </Button>
  );

  const deleteClass = "text-destructive hover:bg-destructive/12 hover:text-destructive";

  const q = query.trim().toLowerCase();
  const visibleChimes = q ? chimes.filter((c) => c.toLowerCase().includes(q)) : chimes;

  return (
    <div className="w-full space-y-5 p-5 lg:p-8">
      <PageHeader
        title="Lock chimes"
        description={`${chimes.length} in the library · ${schedules.length} scheduled`}
      />

      <EditModeBanner />

      <div className="grid grid-cols-1 gap-5 xl:grid-cols-2">
        {/* Active Chime */}
        <Card>
          <CardHeader>
            <CardTitle>Active chime</CardTitle>
            <CardDescription>What the car plays when it locks.</CardDescription>
          </CardHeader>
          <CardContent className="space-y-4">
            <div className="flex min-w-0 items-center gap-3 rounded-xl bg-section p-3 text-section-foreground">
              <span className="min-w-0 flex-1 truncate text-base font-bold">
                {activeExists ? active || "LockChime.wav" : "No active chime set"}
              </span>
              {activeExists && (
                <Button
                  variant={playing === "__active__" ? "default" : "outline"}
                  size="sm"
                  onClick={() => handlePlay("__active__", api.playActiveChimeURL())}
                >
                  {playing === "__active__" ? <Pause /> : <Play />}
                  {playing === "__active__" ? "Stop" : "Play"}
                </Button>
              )}
            </div>
            <div className="flex flex-wrap items-center gap-3">
              <Label className="text-[15px] font-semibold">
                <Switch
                  checked={randomMode.enabled}
                  disabled={groups.length === 0}
                  onCheckedChange={(checked) => applyRandomMode(checked === true, randomMode.group_id || groups[0]?.id || "")}
                />
                Random mode
              </Label>
              {groups.length === 0 ? (
                <span className="text-sm text-muted-foreground">Create a group first</span>
              ) : (
                <Select
                  value={randomMode.group_id || "__none__"}
                  onValueChange={(v) => applyRandomMode(randomMode.enabled, v === "__none__" ? "" : v)}
                >
                  <SelectTrigger aria-label="Random mode group" size="sm">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="__none__">Select group...</SelectItem>
                    {groups.map((g) => (
                      <SelectItem key={g.id} value={g.id}>{g.name}</SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              )}
            </div>
          </CardContent>
        </Card>

        {/* Upload */}
        <Card>
          <CardHeader>
            <CardTitle>Upload chimes</CardTitle>
          </CardHeader>
          <CardContent className="space-y-4">
            {dropZone("chimes", "Drop files here", chimeInputRef, handleUpload)}
            {uploadStatus("chimes")}
            <Label className="text-[15px] font-semibold">
              <Switch
                checked={normalize}
                onCheckedChange={(checked) => setNormalize(checked === true)}
              />
              Normalize volume
            </Label>
            {normalize && (
              <div className="space-y-3">
                <div className="flex items-baseline justify-between gap-3">
                  <Label id="lufs-label" className="text-sm font-semibold text-muted-foreground">
                    Target LUFS
                  </Label>
                  <span className="text-sm font-semibold text-foreground">{targetLUFS} LUFS</span>
                </div>
                <ToggleGroup
                  type="single"
                  variant="outline"
                  size="sm"
                  value={String(targetLUFS)}
                  onValueChange={(v) => v && setTargetLUFS(Number(v))}
                  aria-labelledby="lufs-label"
                  className="flex-wrap"
                >
                  {LUFS_PRESETS.map((p) => (
                    <ToggleGroupItem key={p.value} value={String(p.value)} className="px-3">
                      {p.label}
                    </ToggleGroupItem>
                  ))}
                </ToggleGroup>
                <Slider
                  min={-30}
                  max={-5}
                  step={1}
                  value={[targetLUFS]}
                  onValueChange={([v]) => setTargetLUFS(v)}
                  aria-labelledby="lufs-label"
                  className="py-2"
                />
              </div>
            )}
          </CardContent>
        </Card>
      </div>

      {/* Chime Library */}
      <Card>
        <CardHeader>
          <CardTitle>Library ({chimes.length})</CardTitle>
        </CardHeader>
        <CardContent className="space-y-2">
          <Input
            type="search"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="Filter chimes"
            aria-label="Filter chimes"
          />
          {visibleChimes.length === 0 ? (
            <p className="pt-2 text-[15px] text-muted-foreground">
              {chimes.length === 0 ? "No chimes uploaded yet." : "No chimes match that filter."}
            </p>
          ) : (
            <ul className="divide-y divide-border">
              {visibleChimes.map((c) => (
                <li key={c} className="flex min-w-0 items-center gap-2 py-2">
                  <div className="flex min-w-0 flex-1 flex-col items-start gap-1 sm:flex-row sm:items-center sm:gap-2.5">
                    {c === active && <Badge variant="success">Active</Badge>}
                    {renaming === c ? (
                      <Input
                        type="text"
                        value={newName}
                        onChange={(e) => setNewName(e.target.value)}
                        onKeyDown={(e) => {
                          if (e.key === "Enter") handleRename(c);
                          // Clearing the name makes the blur that follows a no-op.
                          if (e.key === "Escape") { setNewName(""); setRenaming(null); }
                        }}
                        onBlur={() => handleRename(c)}
                        autoFocus
                        aria-label={`Rename ${c}`}
                        className="h-9 w-full min-w-0 sm:flex-1"
                      />
                    ) : (
                      <span className="max-w-full truncate text-[15px] font-medium text-foreground">{c}</span>
                    )}
                  </div>
                  <div className="flex shrink-0 items-center gap-0.5">
                    {playButton(c, c, api.playChimeURL(c))}
                    <Button variant="ghost" size="icon-sm" onClick={() => handleSetActive(c)} disabled={c === active} aria-label={`Set ${c} as active chime`} title="Set as active chime" className="text-muted-foreground">
                      <Check />
                    </Button>
                    <Button variant="ghost" size="icon-sm" onClick={() => { setRenaming(c); setNewName(c); }} aria-label={`Rename ${c}`} title={`Rename ${c}`} className="text-muted-foreground">
                      <Pencil />
                    </Button>
                    <Button asChild variant="ghost" size="icon-sm" className="text-muted-foreground">
                      <a href={`/api/chimes/download/${encodeURIComponent(c)}`} aria-label={`Download ${c}`} title={`Download ${c}`}>
                        <Download />
                      </a>
                    </Button>
                    <Button variant="ghost" size="icon-sm" onClick={() => handleDelete(c)} aria-label={`Delete ${c}`} title={`Delete ${c}`} className={deleteClass}>
                      <Trash2 />
                    </Button>
                  </div>
                </li>
              ))}
            </ul>
          )}
        </CardContent>
      </Card>

      {/* Boombox */}
      <Card>
        <CardHeader>
          <CardTitle>Boombox ({boombox.length})</CardTitle>
          <CardDescription>
            The car offers the first {boomboxMax} files alphabetically.
          </CardDescription>
          {boombox.length > boomboxMax && (
            <CardAction>
              <Badge variant="warning">Only the first {boomboxMax} are selectable</Badge>
            </CardAction>
          )}
        </CardHeader>
        <CardContent className="space-y-4">
          {dropZone("boombox", "Drop Boombox sounds here", boomboxInputRef, handleBoomboxUpload)}
          {uploadStatus("boombox")}
          {boombox.length === 0 ? (
            <p className="text-[15px] text-muted-foreground">No Boombox sounds uploaded yet.</p>
          ) : (
            <ul className="divide-y divide-border">
              {boombox.map((s, i) => (
                <li key={s} className="flex min-w-0 items-center gap-2 py-2">
                  <span className={cn("min-w-0 flex-1 truncate text-[15px] font-medium", i < boomboxMax ? "text-foreground" : "text-muted-foreground")}>
                    {s}
                  </span>
                  <div className="flex shrink-0 items-center">
                    {playButton(`boombox/${s}`, s, api.playBoomboxURL(s))}
                    <Button variant="ghost" size="icon-sm" onClick={() => handleDeleteBoombox(s)} aria-label={`Delete ${s}`} title={`Delete ${s}`} className={deleteClass}>
                      <Trash2 />
                    </Button>
                  </div>
                </li>
              ))}
            </ul>
          )}
        </CardContent>
      </Card>

      <div className="grid grid-cols-1 gap-5 xl:grid-cols-2">
        {/* Groups */}
        <Card>
          <CardHeader>
            <CardTitle>Groups</CardTitle>
            <CardAction>
              <Button variant="outline" size="sm" onClick={() => setShowGroupForm(!showGroupForm)}>
                {showGroupForm ? <X /> : <Plus />}
                {showGroupForm ? "Cancel" : "New Group"}
              </Button>
            </CardAction>
          </CardHeader>
          <CardContent className="space-y-3">
            {showGroupForm && (
              <div className="space-y-3 rounded-xl bg-muted p-4">
                <Input type="text" placeholder="Group name" aria-label="Group name" value={newGroupName} onChange={(e) => setNewGroupName(e.target.value)} />
                <Input type="text" placeholder="Description" aria-label="Description" value={newGroupDesc} onChange={(e) => setNewGroupDesc(e.target.value)} />
                <Button onClick={handleCreateGroup}>Create</Button>
              </div>
            )}
            {groups.length === 0 ? (
              <p className="text-[15px] text-muted-foreground">No groups yet.</p>
            ) : (
              groups.map((g) => (
                <div key={g.id} className="rounded-xl p-4 ring-1 ring-border">
                  <div className="flex items-start justify-between gap-3">
                    <div className="min-w-0">
                      <h3 className="truncate text-base font-bold text-foreground">{g.name}</h3>
                      {g.description && <p className="text-sm text-muted-foreground">{g.description}</p>}
                      <p className="mt-0.5 text-sm text-muted-foreground">{g.chimes?.length || 0} chimes</p>
                    </div>
                    <div className="flex shrink-0">
                      <Button
                        variant={editingGroup === g.id ? "secondary" : "ghost"}
                        size="icon"
                        onClick={() => setEditingGroup(editingGroup === g.id ? null : g.id)}
                        aria-label={`Edit ${g.name}`}
                        aria-expanded={editingGroup === g.id}
                        title={`Edit ${g.name}`}
                        className="text-muted-foreground"
                      >
                        <Pencil />
                      </Button>
                      <Button variant="ghost" size="icon" onClick={() => handleDeleteGroup(g.id)} aria-label={`Delete ${g.name}`} title={`Delete ${g.name}`} className={deleteClass}>
                        <Trash2 />
                      </Button>
                    </div>
                  </div>
                  {editingGroup === g.id && (
                    <div className="mt-3 space-y-2">
                      <p className="text-sm font-semibold text-muted-foreground">Toggle chimes in this group:</p>
                      <ToggleGroup
                        type="multiple"
                        variant="outline"
                        size="sm"
                        value={chimes.filter((c) => g.chimes?.includes(c))}
                        aria-label={`Chimes in ${g.name}`}
                        className="flex-wrap"
                      >
                        {chimes.map((c) => {
                          const inGroup = g.chimes?.includes(c) ?? false;
                          return (
                            <ToggleGroupItem
                              key={c}
                              value={c}
                              onClick={() => handleToggleChimeInGroup(g.id, c, inGroup)}
                              className="max-w-full rounded-full px-3"
                            >
                              <span className="truncate">{c}</span>
                            </ToggleGroupItem>
                          );
                        })}
                      </ToggleGroup>
                    </div>
                  )}
                </div>
              ))
            )}
          </CardContent>
        </Card>

        {/* Schedules */}
        <Card>
          <CardHeader>
            <CardTitle>Schedules</CardTitle>
            <CardAction>
              <Button variant="outline" size="sm" onClick={() => setShowScheduleForm(!showScheduleForm)}>
                {showScheduleForm ? <X /> : <Plus />}
                {showScheduleForm ? "Cancel" : "Add Schedule"}
              </Button>
            </CardAction>
          </CardHeader>
          <CardContent className="space-y-3">
            {showScheduleForm && (
              <div className="space-y-3 rounded-xl bg-muted p-4">
                <Input type="text" placeholder="Schedule name" aria-label="Schedule name" value={schedName} onChange={(e) => setSchedName(e.target.value)} />
                <Select value={schedChime} onValueChange={setSchedChime}>
                  <SelectTrigger className="w-full" aria-label="Chime">
                    <SelectValue placeholder="Select chime..." />
                  </SelectTrigger>
                  <SelectContent>
                    {chimes.map((c) => <SelectItem key={c} value={c}>{c}</SelectItem>)}
                  </SelectContent>
                </Select>
                <Input type="time" aria-label="Time" value={schedTime} onChange={(e) => setSchedTime(e.target.value)} />
                <ToggleGroup
                  type="multiple"
                  variant="outline"
                  size="sm"
                  value={schedDays.map(String)}
                  onValueChange={(v) => setSchedDays(v.map(Number))}
                  aria-label="Days"
                  className="flex-wrap"
                >
                  {DAY_LABELS.map((label, day) => (
                    <ToggleGroupItem key={day} value={String(day)} className="px-3">
                      {label}
                    </ToggleGroupItem>
                  ))}
                </ToggleGroup>
                <Label className="text-[15px] font-semibold">
                  <Switch checked={schedEnabled} onCheckedChange={(checked) => setSchedEnabled(checked === true)} />
                  Enabled
                </Label>
                <Button onClick={handleAddSchedule} disabled={schedDays.length === 0}>Create Schedule</Button>
              </div>
            )}
            {schedules.length === 0 ? (
              <p className="text-[15px] text-muted-foreground">No schedules configured.</p>
            ) : (
              <ul className="divide-y divide-border">
                {schedules.map((s) => (
                  <li key={s.id} className="flex min-w-0 items-center gap-3 py-2.5">
                    <div className="min-w-0 flex-1">
                      <p className="truncate text-[15px] font-semibold text-foreground">{s.name}</p>
                      <p className="truncate text-sm text-muted-foreground">
                        {s.chime_filename} &middot; {s.time}
                        {s.days?.length && s.days.length < 7
                          ? ` · ${s.days.map((d) => DAY_LABELS[d]).join(", ")}`
                          : " · Every day"}
                      </p>
                    </div>
                    <Switch
                      checked={s.enabled}
                      onCheckedChange={() => handleToggleSchedule(s.id)}
                      aria-label={`${s.name ?? s.id} ${s.enabled ? "on" : "off"}`}
                    />
                    <Button variant="ghost" size="icon" onClick={() => handleDeleteSchedule(s.id)} aria-label={`Delete schedule ${s.name ?? s.id}`} title="Delete schedule" className={deleteClass}>
                      <Trash2 />
                    </Button>
                  </li>
                ))}
              </ul>
            )}
          </CardContent>
        </Card>
      </div>
    </div>
  );
}
