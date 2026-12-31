"use client";

import { useCallback, useEffect, useState } from "react";

import { useConfirm } from "@/components/ConfirmDialog";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Switch } from "@/components/ui/switch";
import * as api from "@/lib/api";
import type { DriveSettings, DrivesStatus } from "@/lib/api";

const size = (bytes: number) =>
  bytes >= 2 ** 30 ? `${(bytes / 2 ** 30).toFixed(1).replace(/\.0$/, "")} GB` : bytes > 0 ? `${Math.round(bytes / 2 ** 20)} MB` : "Off";

/** The drives' sizes. Changing them erases every drive, so it asks first. */
export function DrivesCard() {
  const confirm = useConfirm();
  const [status, setStatus] = useState<DrivesStatus | null>(null);
  const [form, setForm] = useState<DriveSettings | null>(null);
  const [error, setError] = useState("");

  const load = useCallback(() => {
    api
      .getDrives()
      .then((s) => {
        setStatus(s);
        setForm((f) => f ?? s.settings);
      })
      .catch(() => {});
  }, []);

  useEffect(load, [load]);
  const busy = status?.busy ?? false;
  useEffect(() => {
    if (!busy) return;
    const timer = setInterval(load, 2000);
    return () => clearInterval(timer);
  }, [busy, load]);

  if (!status || !form) return null;

  const saved = status.settings;
  const edited = (Object.keys(form) as (keyof DriveSettings)[]).some((k) => form[k] !== saved[k]);

  const apply = async () => {
    const ok = await confirm(
      "This erases all three drives: every recording, chime, light show, wrap and song. Copy what you want to keep first.",
      { title: "Erase the drives and make them again?", confirmLabel: "Erase and continue", destructive: true },
    );
    if (!ok) return;
    setError("");
    try {
      await api.recreateDrives({ ...form, show_size: form.show_size.trim(), music_size: form.music_size.trim() });
      setForm(null);
      setStatus({ ...status, busy: true, error: "" });
      load();
    } catch (e) {
      setError(e instanceof Error ? e.message : "The drives were not changed");
    }
  };

  const row = (id: string, label: string, bytes: number, on: "show_enabled" | "music_enabled", field: "show_size" | "music_size") => (
    <div className="space-y-2">
      <Label className="flex items-center gap-3 font-normal leading-normal">
        <Switch checked={form[on]} onCheckedChange={(v) => setForm({ ...form, [on]: v })} disabled={busy} />
        <span className="text-[15px] text-foreground">
          {label} · {size(bytes)} now
        </span>
      </Label>
      {form[on] && (
        <div>
          <Label htmlFor={id}>Size</Label>
          <Input
            id={id}
            className="mt-1.5"
            placeholder="Blank: Argus chooses. Or write 20G, 500M"
            value={form[field]}
            onChange={(e) => setForm({ ...form, [field]: e.target.value })}
            disabled={busy}
          />
        </div>
      )}
    </div>
  );

  return (
    <div className="space-y-5" aria-live="polite">
      {status.differ && !edited && (
        <Alert>
          <AlertDescription>config.yaml asks for other sizes than these drives have. Nothing changes until you apply it here.</AlertDescription>
        </Alert>
      )}
      {(error || status.error) && !busy && (
        <Alert variant="destructive">
          <AlertDescription>{error || status.error}</AlertDescription>
        </Alert>
      )}
      <p className="text-[15px] text-foreground">TeslaCam · {size(status.cam_bytes)} now. It gets the rest of the card.</p>
      {row("drive-show", "Light shows, chimes and wraps", status.show_bytes, "show_enabled", "show_size")}
      {row("drive-music", "Music", status.music_bytes, "music_enabled", "music_size")}
      {(edited || status.differ || busy) && (
        <div className="flex justify-end">
          <Button variant="destructive" onClick={apply} disabled={busy}>
            {busy ? "Making the drives…" : "Erase and apply"}
          </Button>
        </div>
      )}
    </div>
  );
}
