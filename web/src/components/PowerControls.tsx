"use client";

import { useState } from "react";
import * as api from "@/lib/api";
import { Button } from "@/components/ui/button";
import { useConfirm } from "@/components/ConfirmDialog";

const btnCls = "flex-1 bg-card px-3 text-xs font-semibold";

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
          variant="secondary"
          onClick={() => handlePower("reboot")}
          disabled={powerAction !== null}
          className={`${btnCls} hover:border-warning hover:text-warning`}
        >
          {powerAction === "reboot" ? "Rebooting..." : "Restart"}
        </Button>
        <Button
          variant="secondary"
          onClick={() => handlePower("poweroff")}
          disabled={powerAction !== null}
          className={`${btnCls} hover:border-destructive hover:text-destructive`}
        >
          {powerAction === "poweroff" ? "Shutting down..." : "Shut down"}
        </Button>
      </div>
      <Button
        variant="secondary"
        onClick={handleLogout}
        className={`${btnCls} mt-2 w-full hover:border-foreground hover:text-foreground`}
      >
        Sign out
      </Button>
    </>
  );
}
