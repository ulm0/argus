"use client";

import { useEffect, useState, useCallback, useRef } from "react";
import * as api from "@/lib/api";
import type { ChimeGroup, Schedule } from "@/lib/types";
import { useFeatureGuard } from "@/hooks/useFeatureGuard";
import { useToast } from "@/components/Toast";
import EditModeBanner from "@/components/EditModeBanner";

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
    if (!confirm(`Delete "${filename}"?`)) return;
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
    if (!confirm(`Delete "${filename}"?`)) return;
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
    if (!confirm("Delete this group?")) return;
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
    if (!confirm("Delete this schedule?")) return;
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
      <div className="flex min-h-full items-center justify-center">
        <div className="h-8 w-8 animate-spin rounded-full border-4 border-border border-t-primary" />
      </div>
    );
  }

  if (!featureLoading && !available) {
    return (
      <div className="flex min-h-full flex-col items-center justify-center gap-4 p-8 text-center">
        <svg className="h-12 w-12 text-muted-foreground" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={1.5}>
          <path strokeLinecap="round" strokeLinejoin="round" d="M18.364 18.364A9 9 0 005.636 5.636m12.728 12.728A9 9 0 015.636 5.636m12.728 12.728L5.636 5.636" />
        </svg>
        <h1 className="text-xl font-bold text-foreground">Chimes Disabled</h1>
        <p className="max-w-sm text-sm text-muted-foreground">
          Chimes are not enabled. Set <code className="rounded bg-muted px-1">chimes_enabled: true</code> (and <code className="rounded bg-muted px-1">part2_enabled: true</code>) in your <code className="rounded bg-muted px-1">config.yaml</code> and restart Argus.
        </p>
      </div>
    );
  }

  if (loadError) {
    return (
      <div className="flex min-h-full flex-col items-center justify-center gap-3 p-8 text-center">
        <p className="text-sm text-destructive">
          Couldn&apos;t reach the device — this is not an empty library.
        </p>
        <button
          onClick={() => {
            setLoading(true);
            loadAll();
          }}
          className="rounded-sm bg-primary px-4 py-2 text-sm font-medium text-white hover:opacity-90"
        >
          Retry
        </button>
      </div>
    );
  }

  const uploadStatus = (target: "chimes" | "boombox") =>
    uploadTarget === target ? (
      <div className="mt-3 space-y-1">
        {uploading && (
          <p className="text-sm text-secondary-foreground">
            {target === "chimes"
              ? `Processing ${Math.min(uploadDone + 1, uploadTotal)}/${uploadTotal} on device — normalizing takes ~10s`
              : `Uploading ${Math.min(uploadDone + 1, uploadTotal)}/${uploadTotal}`}
          </p>
        )}
        {uploadResults.map((r) => (
          <p
            key={r.name}
            className={`truncate text-xs ${r.error ? "text-destructive" : "text-success"}`}
          >
            {r.name} — {r.error ?? "uploaded"}
          </p>
        ))}
      </div>
    ) : null;

  const q = query.trim().toLowerCase();
  const visibleChimes = q ? chimes.filter((c) => c.toLowerCase().includes(q)) : chimes;

  return (
    <div className="w-full space-y-6 p-6 lg:p-8">
      <h1 className="text-2xl font-bold text-foreground">
        Lock Chimes
      </h1>

      <EditModeBanner />

      {/* Active Chime */}
      <section className="rounded bg-card p-6 shadow-sm">
        <h2 className="text-lg font-semibold text-foreground">
          Active Chime
        </h2>
        <div className="mt-3 flex items-center gap-3">
          <span className="text-sm text-secondary-foreground">
            {activeExists ? active || "LockChime.wav" : "No active chime set"}
          </span>
          {activeExists && (
            <button
              onClick={() => handlePlay("__active__", api.playActiveChimeURL())}
              className={`rounded-sm px-3 py-1.5 text-sm font-medium transition-colors ${
                playing === "__active__"
                  ? "bg-primary text-white"
                  : "border border-border text-secondary-foreground hover:bg-muted"
              }`}
            >
              {playing === "__active__" ? "Stop" : "Play"}
            </button>
          )}
        </div>
        <div className="mt-4 flex flex-wrap items-center gap-3">
          <label className="flex items-center gap-2 text-sm text-secondary-foreground">
            <input
              type="checkbox"
              checked={randomMode.enabled}
              disabled={groups.length === 0}
              onChange={(e) => applyRandomMode(e.target.checked, randomMode.group_id || groups[0]?.id || "")}
              className="h-4 w-4 rounded border-border text-primary focus:ring-primary disabled:opacity-40"
            />
            Random mode
          </label>
          {groups.length === 0 ? (
            <span className="text-xs text-muted-foreground">Create a group first</span>
          ) : (
            <select
              aria-label="Random mode group"
              value={randomMode.group_id}
              onChange={(e) => applyRandomMode(randomMode.enabled, e.target.value)}
              className="rounded-sm border border-border bg-card px-3 py-2 text-sm text-foreground"
            >
              <option value="">Select group...</option>
              {groups.map((g) => (
                <option key={g.id} value={g.id}>{g.name}</option>
              ))}
            </select>
          )}
        </div>
      </section>

      {/* Upload */}
      <section className="rounded bg-card p-6 shadow-sm">
        <h2 className="text-lg font-semibold text-foreground">
          Upload Chimes
        </h2>
        <label
          onDragOver={(e) => {
            e.preventDefault();
            if (!uploading) setDragOver("chimes");
          }}
          onDragLeave={() => setDragOver(null)}
          onDrop={(e) => {
            e.preventDefault();
            setDragOver(null);
            if (!uploading) handleUpload(e.dataTransfer.files);
          }}
          className={`mt-4 flex cursor-pointer flex-col items-center rounded-sm border-2 border-dashed p-8 transition-colors ${
            dragOver === "chimes"
              ? "border-primary bg-primary/10"
              : "border-border hover:border-muted-foreground"
          } ${uploading ? "pointer-events-none opacity-60" : ""}`}
        >
          <svg className="h-8 w-8 text-muted-foreground" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={1.5}>
            <path strokeLinecap="round" strokeLinejoin="round" d="M3 16.5v2.25A2.25 2.25 0 005.25 21h13.5A2.25 2.25 0 0021 18.75V16.5m-13.5-9L12 3m0 0l4.5 4.5M12 3v13.5" />
          </svg>
          <p className="mt-2 text-sm font-medium text-secondary-foreground">
            Drop files here or click to browse
          </p>
          <p className="text-xs text-muted-foreground">WAV, MP3, or OGG</p>
          <input
            type="file"
            multiple
            accept=".wav,.mp3,.ogg"
            className="sr-only"
            onChange={(e) => {
              if (e.target.files) handleUpload(e.target.files);
              // Without this, re-picking the same file fires no change event.
              e.target.value = "";
            }}
          />
        </label>
        {uploadStatus("chimes")}
        <div className="mt-4 space-y-3">
          <label className="flex items-center gap-2 text-sm text-secondary-foreground">
            <input
              type="checkbox"
              checked={normalize}
              onChange={(e) => setNormalize(e.target.checked)}
              className="h-4 w-4 rounded border-border text-primary focus:ring-primary"
            />
            Normalize volume
          </label>
          {normalize && (
            <div>
              <label className="block text-sm font-medium text-secondary-foreground">
                Target LUFS
              </label>
              <div className="mt-1 flex gap-2">
                {LUFS_PRESETS.map((p) => (
                  <button
                    key={p.value}
                    onClick={() => setTargetLUFS(p.value)}
                    className={`rounded px-3 py-1.5 text-xs font-medium transition-colors ${
                      targetLUFS === p.value
                        ? "bg-primary text-white"
                        : "border border-border text-secondary-foreground hover:bg-muted"
                    }`}
                  >
                    {p.label}
                  </button>
                ))}
              </div>
              <input
                type="range"
                min={-30}
                max={-5}
                step={1}
                value={targetLUFS}
                onChange={(e) => setTargetLUFS(Number(e.target.value))}
                className="mt-2 w-full accent-primary"
              />
              <span className="text-xs text-muted-foreground">{targetLUFS} LUFS</span>
            </div>
          )}
        </div>
      </section>

      {/* Chime Library */}
      <section className="rounded bg-card p-6 shadow-sm">
        <h2 className="text-lg font-semibold text-foreground">
          Library ({chimes.length})
        </h2>
        <input
          type="search"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          placeholder="Filter chimes"
          className="mt-3 block w-full rounded-sm border border-border bg-card px-3 py-2 text-sm text-foreground"
        />
        {visibleChimes.length === 0 ? (
          <p className="mt-4 text-sm text-muted-foreground">
            {chimes.length === 0 ? "No chimes uploaded yet." : "No chimes match that filter."}
          </p>
        ) : (
          <div className="mt-4 divide-y divide-border">
            {visibleChimes.map((c) => (
              <div key={c} className="flex items-center justify-between py-3">
                <div className="flex min-w-0 flex-1 items-center gap-3 overflow-hidden">
                  {c === active && (
                    <span className="shrink-0 rounded bg-success/12 px-2 py-0.5 text-xs font-medium text-success">
                      Active
                    </span>
                  )}
                  {renaming === c ? (
                    <input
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
                      className="min-w-0 flex-1 rounded border border-primary bg-card px-2 py-0.5 text-sm text-foreground"
                    />
                  ) : (
                    <span className="truncate text-sm text-foreground">
                      {c}
                    </span>
                  )}
                </div>
                <div className="flex shrink-0 items-center gap-2">
                  <button
                    onClick={() => handlePlay(c, api.playChimeURL(c))}
                    aria-label={playing === c ? `Stop ${c}` : `Play ${c}`}
                    title={playing === c ? `Stop ${c}` : `Play ${c}`}
                    className={`rounded-sm p-2.5 text-xs transition-colors ${
                      playing === c
                        ? "bg-primary/10 text-primary"
                        : "text-muted-foreground hover:bg-muted"
                    }`}
                  >
                    <svg className="h-4 w-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
                      {playing === c ? (
                        <path strokeLinecap="round" strokeLinejoin="round" d="M6 4h4v16H6zM14 4h4v16h-4z" />
                      ) : (
                        <path strokeLinecap="round" strokeLinejoin="round" d="M5 3l14 9-14 9V3z" />
                      )}
                    </svg>
                  </button>
                  <button onClick={() => handleSetActive(c)} disabled={c === active} aria-label={`Set ${c} as active chime`} title="Set as active chime" className="rounded-sm p-2.5 text-xs text-muted-foreground hover:bg-muted disabled:opacity-30">
                    <svg className="h-4 w-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
                      <path strokeLinecap="round" strokeLinejoin="round" d="M5 13l4 4L19 7" />
                    </svg>
                  </button>
                  <button onClick={() => { setRenaming(c); setNewName(c); }} aria-label={`Rename ${c}`} title={`Rename ${c}`} className="rounded-sm p-2.5 text-xs text-muted-foreground transition-colors hover:bg-muted">
                    <svg className="h-4 w-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
                      <path strokeLinecap="round" strokeLinejoin="round" d="M11 5H6a2 2 0 00-2 2v11a2 2 0 002 2h11a2 2 0 002-2v-5m-1.414-9.414a2 2 0 112.828 2.828L11.828 15H9v-2.828l8.586-8.586z" />
                    </svg>
                  </button>
                  <a href={`/api/chimes/download/${encodeURIComponent(c)}`} aria-label={`Download ${c}`} title={`Download ${c}`} className="rounded-sm p-2.5 text-xs text-muted-foreground transition-colors hover:bg-muted">
                    <svg className="h-4 w-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
                      <path strokeLinecap="round" strokeLinejoin="round" d="M4 16v1a3 3 0 003 3h10a3 3 0 003-3v-1m-4-4l-4 4m0 0l-4-4m4 4V4" />
                    </svg>
                  </a>
                  <button onClick={() => handleDelete(c)} aria-label={`Delete ${c}`} title={`Delete ${c}`} className="rounded-sm p-2.5 text-xs text-destructive transition-colors hover:bg-destructive/12">
                    <svg className="h-4 w-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
                      <path strokeLinecap="round" strokeLinejoin="round" d="M19 7l-.867 12.142A2 2 0 0116.138 21H7.862a2 2 0 01-1.995-1.858L5 7m5 4v6m4-6v6m1-10V4a1 1 0 00-1-1h-4a1 1 0 00-1 1v3M4 7h16" />
                    </svg>
                  </button>
                </div>
              </div>
            ))}
          </div>
        )}
      </section>

      {/* Boombox */}
      <section className="rounded bg-card p-6 shadow-sm">
        <div className="flex flex-wrap items-center gap-3">
          <h2 className="text-lg font-semibold text-foreground">
            Boombox ({boombox.length})
          </h2>
          {boombox.length > boomboxMax && (
            <span className="rounded bg-warning/12 px-2 py-0.5 text-xs font-medium text-warning">
              Only the first {boomboxMax} are selectable
            </span>
          )}
        </div>
        <p className="mt-1 text-sm text-muted-foreground">
          The car offers the first {boomboxMax} files alphabetically.
        </p>
        <label
          onDragOver={(e) => {
            e.preventDefault();
            if (!uploading) setDragOver("boombox");
          }}
          onDragLeave={() => setDragOver(null)}
          onDrop={(e) => {
            e.preventDefault();
            setDragOver(null);
            if (!uploading) handleBoomboxUpload(e.dataTransfer.files);
          }}
          className={`mt-4 flex cursor-pointer flex-col items-center rounded-sm border-2 border-dashed p-6 transition-colors ${
            dragOver === "boombox"
              ? "border-primary bg-primary/10"
              : "border-border hover:border-muted-foreground"
          } ${uploading ? "pointer-events-none opacity-60" : ""}`}
        >
          <p className="text-sm font-medium text-secondary-foreground">
            Drop Boombox sounds here or click to browse
          </p>
          <p className="text-xs text-muted-foreground">WAV, MP3, or OGG</p>
          <input
            type="file"
            multiple
            accept=".wav,.mp3,.ogg"
            className="sr-only"
            onChange={(e) => {
              if (e.target.files) handleBoomboxUpload(e.target.files);
              e.target.value = "";
            }}
          />
        </label>
        {uploadStatus("boombox")}
        {boombox.length === 0 ? (
          <p className="mt-4 text-sm text-muted-foreground">No Boombox sounds uploaded yet.</p>
        ) : (
          <div className="mt-4 divide-y divide-border">
            {boombox.map((s, i) => (
              <div key={s} className="flex items-center justify-between py-3">
                <span className={`truncate text-sm ${i < boomboxMax ? "text-foreground" : "text-muted-foreground"}`}>
                  {s}
                </span>
                <div className="flex shrink-0 items-center gap-2">
                  <button
                    onClick={() => handlePlay(`boombox/${s}`, api.playBoomboxURL(s))}
                    aria-label={playing === `boombox/${s}` ? `Stop ${s}` : `Play ${s}`}
                    title={playing === `boombox/${s}` ? `Stop ${s}` : `Play ${s}`}
                    className={`rounded-sm p-2.5 transition-colors ${
                      playing === `boombox/${s}`
                        ? "bg-primary/10 text-primary"
                        : "text-muted-foreground hover:bg-muted"
                    }`}
                  >
                    <svg className="h-4 w-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
                      {playing === `boombox/${s}` ? (
                        <path strokeLinecap="round" strokeLinejoin="round" d="M6 4h4v16H6zM14 4h4v16h-4z" />
                      ) : (
                        <path strokeLinecap="round" strokeLinejoin="round" d="M5 3l14 9-14 9V3z" />
                      )}
                    </svg>
                  </button>
                  <button onClick={() => handleDeleteBoombox(s)} aria-label={`Delete ${s}`} title={`Delete ${s}`} className="rounded-sm p-2.5 text-destructive transition-colors hover:bg-destructive/12">
                    <svg className="h-4 w-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
                      <path strokeLinecap="round" strokeLinejoin="round" d="M19 7l-.867 12.142A2 2 0 0116.138 21H7.862a2 2 0 01-1.995-1.858L5 7m5 4v6m4-6v6m1-10V4a1 1 0 00-1-1h-4a1 1 0 00-1 1v3M4 7h16" />
                    </svg>
                  </button>
                </div>
              </div>
            ))}
          </div>
        )}
      </section>

      {/* Groups */}
      <section className="rounded bg-card p-6 shadow-sm">
        <div className="flex items-center justify-between">
          <h2 className="text-lg font-semibold text-foreground">Groups</h2>
          <button onClick={() => setShowGroupForm(!showGroupForm)} className="rounded-sm border border-border px-3 py-1.5 text-sm font-medium text-secondary-foreground transition-colors hover:bg-muted">
            {showGroupForm ? "Cancel" : "New Group"}
          </button>
        </div>
        {showGroupForm && (
          <div className="mt-4 space-y-3 rounded-sm bg-muted p-4">
            <input type="text" placeholder="Group name" value={newGroupName} onChange={(e) => setNewGroupName(e.target.value)} className="block w-full rounded-sm border border-border bg-card px-3 py-2 text-sm text-foreground" />
            <input type="text" placeholder="Description" value={newGroupDesc} onChange={(e) => setNewGroupDesc(e.target.value)} className="block w-full rounded-sm border border-border bg-card px-3 py-2 text-sm text-foreground" />
            <button onClick={handleCreateGroup} className="rounded bg-primary px-4 py-2 text-sm font-medium text-white transition-colors hover:bg-primary/90">Create</button>
          </div>
        )}
        {groups.length === 0 ? (
          <p className="mt-4 text-sm text-muted-foreground">No groups yet.</p>
        ) : (
          <div className="mt-4 space-y-4">
            {groups.map((g) => (
              <div key={g.id} className="rounded-sm border border-border p-4">
                <div className="flex items-start justify-between">
                  <div>
                    <h3 className="font-semibold text-foreground">{g.name}</h3>
                    {g.description && <p className="text-xs text-muted-foreground">{g.description}</p>}
                    <p className="mt-1 text-xs text-muted-foreground">{g.chimes?.length || 0} chimes</p>
                  </div>
                  <div className="flex gap-2">
                    <button onClick={() => setEditingGroup(editingGroup === g.id ? null : g.id)} aria-label={`Edit ${g.name}`} title={`Edit ${g.name}`} className="rounded-sm p-2.5 text-muted-foreground hover:bg-muted">
                      <svg className="h-4 w-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}><path strokeLinecap="round" strokeLinejoin="round" d="M11 5H6a2 2 0 00-2 2v11a2 2 0 002 2h11a2 2 0 002-2v-5m-1.414-9.414a2 2 0 112.828 2.828L11.828 15H9v-2.828l8.586-8.586z" /></svg>
                    </button>
                    <button onClick={() => handleDeleteGroup(g.id)} aria-label={`Delete ${g.name}`} title={`Delete ${g.name}`} className="rounded-sm p-2.5 text-destructive hover:bg-destructive/12">
                      <svg className="h-4 w-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}><path strokeLinecap="round" strokeLinejoin="round" d="M19 7l-.867 12.142A2 2 0 0116.138 21H7.862a2 2 0 01-1.995-1.858L5 7m5 4v6m4-6v6m1-10V4a1 1 0 00-1-1h-4a1 1 0 00-1 1v3M4 7h16" /></svg>
                    </button>
                  </div>
                </div>
                {editingGroup === g.id && (
                  <div className="mt-3 space-y-1">
                    <p className="text-xs font-medium text-secondary-foreground">Toggle chimes in this group:</p>
                    <div className="flex flex-wrap gap-1">
                      {chimes.map((c) => {
                        const inGroup = g.chimes?.includes(c) ?? false;
                        return (
                          <button key={c} onClick={() => handleToggleChimeInGroup(g.id, c, inGroup)} className={`rounded px-2.5 py-1 text-xs font-medium transition-colors ${inGroup ? "bg-primary/10 text-primary" : "bg-muted text-muted-foreground hover:bg-border"}`}>
                            {c}
                          </button>
                        );
                      })}
                    </div>
                  </div>
                )}
              </div>
            ))}
          </div>
        )}
      </section>

      {/* Schedules */}
      <section className="rounded bg-card p-6 shadow-sm">
        <div className="flex items-center justify-between">
          <h2 className="text-lg font-semibold text-foreground">Schedules</h2>
          <button onClick={() => setShowScheduleForm(!showScheduleForm)} className="rounded-sm border border-border px-3 py-1.5 text-sm font-medium text-secondary-foreground transition-colors hover:bg-muted">
            {showScheduleForm ? "Cancel" : "Add Schedule"}
          </button>
        </div>
        {showScheduleForm && (
          <div className="mt-4 space-y-3 rounded-sm bg-muted p-4">
            <input type="text" placeholder="Schedule name" value={schedName} onChange={(e) => setSchedName(e.target.value)} className="block w-full rounded-sm border border-border bg-card px-3 py-2 text-sm text-foreground" />
            <select value={schedChime} onChange={(e) => setSchedChime(e.target.value)} className="block w-full rounded-sm border border-border bg-card px-3 py-2 text-sm text-foreground">
              <option value="">Select chime...</option>
              {chimes.map((c) => <option key={c} value={c}>{c}</option>)}
            </select>
            <input type="time" value={schedTime} onChange={(e) => setSchedTime(e.target.value)} className="block w-full rounded-sm border border-border bg-card px-3 py-2 text-sm text-foreground" />
            <div className="flex flex-wrap gap-2">
              {DAY_LABELS.map((label, day) => {
                const on = schedDays.includes(day);
                return (
                  <button
                    key={day}
                    aria-pressed={on}
                    onClick={() =>
                      setSchedDays((prev) =>
                        prev.includes(day) ? prev.filter((d) => d !== day) : [...prev, day],
                      )
                    }
                    className={`rounded px-3 py-2 text-xs font-medium transition-colors ${
                      on
                        ? "bg-primary text-white"
                        : "border border-border text-secondary-foreground hover:bg-muted"
                    }`}
                  >
                    {label}
                  </button>
                );
              })}
            </div>
            <label className="flex items-center gap-2 text-sm text-secondary-foreground">
              <input type="checkbox" checked={schedEnabled} onChange={(e) => setSchedEnabled(e.target.checked)} className="h-4 w-4 rounded border-border text-primary focus:ring-primary" />
              Enabled
            </label>
            <button onClick={handleAddSchedule} disabled={schedDays.length === 0} className="rounded bg-primary px-4 py-2 text-sm font-medium text-white transition-colors hover:bg-primary/90 disabled:opacity-40">Create Schedule</button>
          </div>
        )}
        {schedules.length === 0 ? (
          <p className="mt-4 text-sm text-muted-foreground">No schedules configured.</p>
        ) : (
          <div className="mt-4 divide-y divide-border">
            {schedules.map((s) => (
              <div key={s.id} className="flex items-center justify-between py-3">
                <div>
                  <p className="text-sm font-medium text-foreground">{s.name}</p>
                  <p className="text-xs text-muted-foreground">
                    {s.chime_filename} &middot; {s.time}
                    {s.days?.length && s.days.length < 7
                      ? ` · ${s.days.map((d) => DAY_LABELS[d]).join(", ")}`
                      : " · Every day"}
                  </p>
                </div>
                <div className="flex items-center gap-2">
                  <button onClick={() => handleToggleSchedule(s.id)} className={`rounded px-2.5 py-1 text-xs font-medium ${s.enabled ? "bg-success/12 text-success" : "bg-muted text-muted-foreground"}`}>
                    {s.enabled ? "On" : "Off"}
                  </button>
                  <button onClick={() => handleDeleteSchedule(s.id)} aria-label={`Delete schedule ${s.name ?? s.id}`} title="Delete schedule" className="rounded-sm p-2.5 text-destructive hover:bg-destructive/12">
                    <svg className="h-4 w-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}><path strokeLinecap="round" strokeLinejoin="round" d="M19 7l-.867 12.142A2 2 0 0116.138 21H7.862a2 2 0 01-1.995-1.858L5 7m5 4v6m4-6v6m1-10V4a1 1 0 00-1-1h-4a1 1 0 00-1 1v3M4 7h16" /></svg>
                  </button>
                </div>
              </div>
            ))}
          </div>
        )}
      </section>
    </div>
  );
}
