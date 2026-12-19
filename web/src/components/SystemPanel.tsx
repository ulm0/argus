"use client";

import { useCallback, useEffect, useState } from "react";
import * as api from "@/lib/api";
import PowerControls from "@/components/PowerControls";
import { EDIT_MODE_CONFIRM } from "@/components/EditModeBanner";
import { useToast } from "@/components/Toast";
import { useConfirm } from "@/components/ConfirmDialog";
import { Badge } from "@/components/ui/badge";
import { Card } from "@/components/ui/card";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import type {
  AppStatus,
  APStatus,
  WifiStatus,
  GadgetState,
  SambaStatus,
  TelegramStatus,
  ModeToken,
} from "@/lib/types";

export function ModeBadge({ mode, label }: { mode: ModeToken; label: string }) {
  const variant = mode === "present" ? "success" : mode === "edit" ? "warning" : "secondary";
  return (
    <Badge variant={variant}>
      <span aria-hidden className="size-1.5 rounded-full bg-current" />
      {label}
    </Badge>
  );
}

// SignalStrength renders a 4-bar WiFi indicator colored by RSSI bucket.
//   >= -55 dBm -> 4 bars, green   (excellent)
//   -55 .. -65 -> 3 bars, green   (good)
//   -65 .. -75 -> 2 bars, yellow  (fair)
//   -75 .. -85 -> 1 bar,  red     (weak)
//   < -85      -> 0 bars, red     (no usable signal)
export function SignalStrength({ rssi }: { rssi: number }) {
  let bars: number;
  let color: string;
  if (rssi >= -55) {
    bars = 4;
    color = "var(--success)";
  } else if (rssi >= -65) {
    bars = 3;
    color = "var(--success)";
  } else if (rssi >= -75) {
    bars = 2;
    color = "var(--warning)";
  } else if (rssi >= -85) {
    bars = 1;
    color = "var(--destructive)";
  } else {
    bars = 0;
    color = "var(--destructive)";
  }

  return (
    <div className="flex items-center gap-1.5" title={`Signal: ${rssi} dBm`}>
      <div aria-hidden className="flex items-end gap-0.5">
        {[1, 2, 3, 4].map((step) => (
          <div
            key={step}
            className="w-1 rounded-full"
            style={{
              height: `${step * 2.5 + 3}px`,
              backgroundColor: step <= bars ? color : "var(--input)",
            }}
          />
        ))}
      </div>
      <span className="text-xs text-muted-foreground">{rssi} dBm</span>
    </div>
  );
}

export function StatusBadge({ active, activeLabel, inactiveLabel }: { active: boolean; activeLabel: string; inactiveLabel: string }) {
  return (
    <Badge variant={active ? "success" : "secondary"}>
      <span aria-hidden className="size-1.5 rounded-full bg-current" />
      {active ? activeLabel : inactiveLabel}
    </Badge>
  );
}

function Row({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="flex items-center justify-between gap-3 py-3">
      <span className="text-[15px] font-semibold text-foreground">{label}</span>
      {children}
    </div>
  );
}

/** The device's live state and its two big switches (USB mode, power). Polls
 *  only while `active`: the desktop column while it is on screen, the phone's
 *  status sheet while it is open. Each poll forks nmcli/iw on the Pi. */
export function SystemStatus({ active }: { active: boolean }) {
  const [status, setStatus] = useState<AppStatus | null>(null);
  const [apStatus, setApStatus] = useState<APStatus | null>(null);
  const [wifiStatus, setWifiStatus] = useState<WifiStatus | null>(null);
  const [gadget, setGadget] = useState<GadgetState | null>(null);
  const [telegram, setTelegram] = useState<TelegramStatus | null>(null);
  const [samba, setSamba] = useState<SambaStatus | null>(null);
  const [switching, setSwitching] = useState(false);
  // Two consecutive all-failed polls means everything on screen is older than
  // two poll intervals — derived from the polling already in place.
  const [failedPolls, setFailedPolls] = useState(0);
  const { showToast } = useToast();
  const confirm = useConfirm();

  const loadAll = useCallback(async () => {
    if (document.hidden) return;
    const results = await Promise.allSettled([
      api.getStatus(),
      api.getAPStatus(),
      api.getWifiStatus(),
      api.getGadgetState(),
      api.getTelegramStatus(),
      api.getSambaStatus(),
    ]);
    if (results[0].status === "fulfilled") setStatus(results[0].value);
    if (results[1].status === "fulfilled") setApStatus(results[1].value);
    if (results[2].status === "fulfilled") setWifiStatus(results[2].value);
    if (results[3].status === "fulfilled") setGadget(results[3].value);
    if (results[4].status === "fulfilled") setTelegram(results[4].value);
    if (results[5].status === "fulfilled") setSamba(results[5].value);
    setFailedPolls((n) => (results.some((r) => r.status === "fulfilled") ? 0 : n + 1));
  }, []);

  useEffect(() => {
    if (!active) return;
    loadAll();
    const id = setInterval(loadAll, 15000);
    // Returning to a backgrounded tab must show fresh data, not whatever was on
    // screen when it was hidden (loadAll no-ops while hidden).
    const onVisibility = () => {
      if (!document.hidden) loadAll();
    };
    document.addEventListener("visibilitychange", onVisibility);
    return () => {
      clearInterval(id);
      document.removeEventListener("visibilitychange", onVisibility);
    };
  }, [active, loadAll]);

  const handleModeSwitch = async (mode: "present" | "edit") => {
    if (mode === "edit" && !(await confirm(EDIT_MODE_CONFIRM, { confirmLabel: "Switch to Edit mode" }))) return;
    setSwitching(true);
    try {
      if (mode === "present") await api.switchToPresent();
      else await api.switchToEdit();
      const s = await api.getStatus();
      setStatus(s);
    } catch (e) {
      // A silent failure leaves the badge showing a mode the device is not in —
      // the user drives off believing Sentry is recording.
      showToast(e instanceof Error ? e.message : "Mode switch failed", false);
    } finally {
      setSwitching(false);
    }
  };

  return (
    <div className="space-y-4">
      {failedPolls >= 2 && <Badge variant="warning">Data stale</Badge>}

      <Card size="sm" className="gap-3 px-4">
        <div className="flex items-center justify-between gap-3">
          <span className="text-[15px] font-bold text-foreground">USB mode</span>
          {status && <ModeBadge mode={status.mode} label={status.mode_label} />}
        </div>
        <ToggleGroup
          type="single"
          variant="outline"
          spacing={0}
          value={status?.mode === "present" || status?.mode === "edit" ? status.mode : ""}
          onValueChange={(v) => {
            if ((v === "present" || v === "edit") && v !== status?.mode) handleModeSwitch(v);
          }}
          disabled={switching}
          aria-label="USB mode"
          className="w-full"
        >
          <ToggleGroupItem value="present" className="flex-1">
            Present
          </ToggleGroupItem>
          <ToggleGroupItem value="edit" className="flex-1">
            Edit
          </ToggleGroupItem>
        </ToggleGroup>
        <p className="text-sm text-muted-foreground">
          {switching ? "Switching…" : "Present: the car records. Edit: manage files."}
        </p>
      </Card>

      <Card size="sm" className="gap-0 px-4 py-1">
        <div className="divide-y divide-border">
          {status?.hostname && (
            <Row label="Hostname">
              <span className="truncate text-[15px] text-muted-foreground">{status.hostname}</span>
            </Row>
          )}
          <Row label="Access point">
            <StatusBadge
              active={!!apStatus?.active}
              activeLabel={apStatus?.ssid || "On"}
              inactiveLabel="Off"
            />
          </Row>
          {apStatus?.active && apStatus.client_count > 0 && (
            <p className="pb-3 text-sm text-muted-foreground">
              {apStatus.client_count} client{apStatus.client_count > 1 ? "s" : ""} connected
            </p>
          )}
          <Row label="WiFi">
            <StatusBadge
              active={!!wifiStatus?.connection?.connected}
              activeLabel={wifiStatus?.connection?.ssid || "Connected"}
              inactiveLabel="Disconnected"
            />
          </Row>
          {wifiStatus?.connection?.connected && (wifiStatus.connection.ip || wifiStatus.connection.signal != null) && (
            <div className="flex items-center justify-between gap-3 pb-3">
              {wifiStatus.connection.ip && (
                <span className="font-mono text-xs text-muted-foreground">{wifiStatus.connection.ip}</span>
              )}
              {wifiStatus.connection.signal != null && <SignalStrength rssi={wifiStatus.connection.signal} />}
            </div>
          )}
          {gadget && (
            <Row label="USB gadget">
              <StatusBadge active={gadget.gadget_present} activeLabel="Bound" inactiveLabel="Unbound" />
            </Row>
          )}
          {telegram?.bot_configured && (
            <Row label="Telegram">
              <StatusBadge
                active={telegram.online}
                activeLabel={telegram.queue_size > 0 ? `Online · ${telegram.queue_size} queued` : "Online"}
                inactiveLabel={telegram.queue_size > 0 ? `Offline · ${telegram.queue_size} queued` : "Offline"}
              />
            </Row>
          )}
          <Row label="Samba">
            {samba && !samba.enabled ? (
              <StatusBadge active={false} activeLabel="Disabled" inactiveLabel="Disabled" />
            ) : (
              <StatusBadge
                active={!!samba?.password_set}
                activeLabel={samba ? `${samba.shares.length} share${samba.shares.length !== 1 ? "s" : ""}` : "Configured"}
                inactiveLabel="Not set"
              />
            )}
          </Row>
        </div>
      </Card>

      <Card size="sm" className="gap-0 px-4">
        <span className="text-[15px] font-bold text-foreground">Power</span>
        <PowerControls />
      </Card>
    </div>
  );
}

export default function SystemPanel() {
  // The column is display:none below xl; only poll while it can be seen.
  const [wide, setWide] = useState(false);
  useEffect(() => {
    const mql = window.matchMedia("(min-width: 1280px)");
    const sync = () => setWide(mql.matches);
    sync();
    mql.addEventListener("change", sync);
    return () => mql.removeEventListener("change", sync);
  }, []);

  return (
    <aside
      aria-label="System status"
      className="hidden w-(--panel-width) shrink-0 overflow-y-auto border-l border-border bg-background p-5 xl:block"
    >
      <h2 className="mb-4 text-lg font-extrabold text-foreground">Device</h2>
      <SystemStatus active={wide} />
    </aside>
  );
}
