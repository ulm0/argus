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

/** Installs updates and follows them across the restart. */
export function InstallUpdate({ status, onStatus }: { status: UpdateStatus; onStatus: (s: UpdateStatus) => void }) {
  const confirm = useConfirm();
  const [starting, setStarting] = useState(false);
  const [offline, setOffline] = useState(false);
  const [failed, setFailed] = useState("");
  const [checking, setChecking] = useState(false);

  const { install, card_image: card } = status;
  const phase = install.phase;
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

  const start = async (again = false) => {
    const ok = await confirm(
      card
        ? "Argus downloads the update and then restarts. The car stops recording during the restart. If the new version does not work, Argus goes back to this one by itself."
        : "Argus downloads the update and then restarts. The web page is gone for a moment.",
      { title: again ? `Install ${status.current} again?` : `Install ${status.latest} now?`, confirmLabel: "Install" },
    );
    if (!ok) return;
    setFailed("");
    setStarting(true);
    try {
      await api.installUpdate(again);
    } catch (e) {
      setStarting(false);
      setFailed(e instanceof Error ? e.message : "The update did not start");
    }
  };

  const check = async () => {
    setFailed("");
    setChecking(true);
    try {
      onStatus(await api.checkForUpdate());
    } catch (e) {
      setFailed(e instanceof Error ? e.message : "GitHub did not answer");
    } finally {
      setChecking(false);
    }
  };

  const percent = install.total ? Math.floor((100 * (install.done ?? 0)) / install.total) : undefined;
  const error = failed || install.error;
  const undone = install.last && !install.last.ok ? install.last : undefined;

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
          <AlertDescription>{failed || `The update was not installed: ${error}`}</AlertDescription>
        </Alert>
      )}
      {!busy && !error && undone && (
        <Alert>
          <AlertDescription>
            {undone.version} did not work here, so Argus went back to this version. Cause: {undone.cause}
          </AlertDescription>
        </Alert>
      )}
      {!busy && install.unavailable && (
        <p className="text-[15px] text-muted-foreground">Updates cannot be installed here: {install.unavailable}.</p>
      )}
      {!busy && !install.unavailable && status.update_available && (
        <Button onClick={() => start()}>Install {status.latest} now</Button>
      )}
      {!busy && !status.update_available && (
        <div className="space-y-2">
          <div className="flex flex-wrap gap-2">
            <Button variant="outline" onClick={check} disabled={checking}>
              {checking ? "Checking…" : "Check now"}
            </Button>
            {!install.unavailable && status.checked_at && (
              <Button variant="ghost" onClick={() => start(true)}>
                Install this version again
              </Button>
            )}
          </div>
          <p className="text-sm text-muted-foreground">
            {status.checked_at
              ? `Last checked ${new Date(status.checked_at).toLocaleString()}. When there is a new version, you install it here.`
              : "Not checked yet. When there is a new version, you install it here."}
          </p>
        </div>
      )}
    </div>
  );
}
