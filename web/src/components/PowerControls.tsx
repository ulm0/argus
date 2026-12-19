"use client";

import { useState } from "react";
import * as api from "@/lib/api";
import { Button } from "@/components/ui/button";
import { useConfirm } from "@/components/ConfirmDialog";


// PowerControls is rendered both in SystemPanel (xl and up) and in the dashboard's
// xl:hidden card, so a phone can sign out and reboot a wedged gadget without
// having to pull the plug.
export default function PowerControls() {
  const [powerAction, setPowerAction] = useState<"reboot" | "poweroff" | null>(null);
  const confirm = useConfirm();

  const handleLogout = async () => {
    try {
      await api.logout();
    } catch {
      /* ignore — we reload regardless */
    }
    // Reload so AuthGate re-evaluates auth status (shows login if enabled).
    window.location.reload();
  };

  const handlePower = async (action: "reboot" | "poweroff") => {
    const msg =
      action === "reboot"
        ? "Reboot the device?"
        : "Shut down Argus? Dashcam/Sentry recording stops and the device stays OFF until power is physically reconnected.";
    if (
      !(await confirm(msg, {
        destructive: action === "poweroff",
        confirmLabel: action === "reboot" ? "Restart" : "Shut down",
      }))
    )
      return;
    setPowerAction(action);
    try {
      if (action === "reboot") await api.rebootSystem();
      else await api.powerOffSystem();
    } catch {
      // The request will be cut off as the host goes down — that's expected.
      // Anything truly fatal will surface when the user reloads the page.
    }
  };

  return (
    <>
      <div className="mt-3 flex gap-2">
        <Button
          variant="outline"
          onClick={() => handlePower("reboot")}
          disabled={powerAction !== null}
          className="flex-1"
        >
          {powerAction === "reboot" ? "Rebooting..." : "Restart"}
        </Button>
        <Button
          variant="outline"
          onClick={() => handlePower("poweroff")}
          disabled={powerAction !== null}
          className="flex-1 text-destructive hover:text-destructive"
        >
          {powerAction === "poweroff" ? "Shutting down..." : "Shut down"}
        </Button>
      </div>
      <Button
        variant="ghost"
        onClick={handleLogout}
        className="mt-2 w-full"
      >
        Sign out
      </Button>
    </>
  );
}
