"use client";

import { useEffect, useState } from "react";

import { useConfirm } from "@/components/ConfirmDialog";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Progress } from "@/components/ui/progress";
import * as api from "@/lib/api";
import type { UpdateStatus } from "@/lib/types";

const PHASES: Record<string, string> = {
  download: "Downloading the update",
  write: "Writing the update",
  verify: "Checking the update",
  restart: "Restarting into the update",
  trial: "Making sure the update works",
};

/** Installs updates on the Argus card image and follows them across the restart. */
export function ImageUpdate({ status, onStatus }: { status: UpdateStatus; onStatus: (s: UpdateStatus) => void }) {
  const confirm = useConfirm();
  const [starting, setStarting] = useState(false);
  const [offline, setOffline] = useState(false);
  const [failed, setFailed] = useState("");

  const image = status.image;
  const phase = image?.phase;
  const busy = starting || Boolean(phase);

  // The status is polled only while something runs. The device drops off during the restart: keep asking.
  useEffect(() => {
    if (!busy) return;
    const timer = setInterval(() => {
      api
        .getUpdateStatus()
        .then((s) => {
          setOffline(false);
          setStarting(false);
          onStatus(s);
        })
        .catch(() => setOffline(true));
    }, 2000);
    return () => clearInterval(timer);
  }, [busy, onStatus]);

  if (!image) return null;

  const install = async () => {
    const ok = await confirm(
      "Argus downloads the update and then restarts. The car stops recording during the restart. If the new version does not work, Argus goes back to this one by itself.",
      { title: `Install ${status.latest}?`, confirmLabel: "Install" },
    );
    if (!ok) return;
    setFailed("");
    setStarting(true);
    try {
      await api.installUpdate();
    } catch (e) {
      setStarting(false);
      setFailed(e instanceof Error ? e.message : "The update did not start");
    }
  };

  const percent = image.total ? Math.floor((100 * (image.done ?? 0)) / image.total) : undefined;
  const error = failed || image.error;
  const undone = image.last && !image.last.ok ? image.last : undefined;

  return (
    <div className="mb-5 space-y-4" aria-live="polite">
      {busy && (
        <div className="space-y-2">
          <p className="text-[15px] text-foreground">
            {offline ? "Waiting for Argus to come back" : (phase && PHASES[phase]) || "Starting the update"}
            {!offline && phase !== "verify" && percent !== undefined ? ` · ${percent}%` : "…"}
          </p>
          {!offline && phase !== "verify" && percent !== undefined && (
            <Progress value={percent} aria-label={phase && PHASES[phase]} />
          )}
          <p className="text-sm text-muted-foreground">Keep the Pi plugged in. This can take several minutes.</p>
        </div>
      )}
      {!busy && error && (
        <Alert variant="destructive">
          <AlertDescription>The update was not installed: {error}</AlertDescription>
        </Alert>
      )}
      {!busy && !error && undone && (
        <Alert>
          <AlertDescription>
            {undone.version} did not work here, so Argus went back to this version. Cause: {undone.cause}
          </AlertDescription>
        </Alert>
      )}
      {!busy && image.unavailable && (
        <p className="text-[15px] text-muted-foreground">Updates cannot be installed here: {image.unavailable}.</p>
      )}
      {!busy && !image.unavailable && status.update_available && (
        <Button onClick={install}>Install {status.latest}</Button>
      )}
    </div>
  );
}
