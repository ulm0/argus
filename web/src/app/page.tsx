"use client";

import { useEffect, useState, useCallback } from "react";
import * as api from "@/lib/api";
import PowerControls from "@/components/PowerControls";
import { EDIT_MODE_CONFIRM } from "@/components/EditModeBanner";
import { StatusBadge, SignalStrength } from "@/components/SystemPanel";
import { useToast } from "@/components/Toast";
import { useConfirm } from "@/components/ConfirmDialog";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Progress } from "@/components/ui/progress";
import { cn } from "@/lib/utils";
import type {
  CompleteAnalytics,
  SystemMetrics,
  AppStatus,
  APStatus,
  WifiStatus,
  GadgetState,
} from "@/lib/types";

function fmt(bytes: number): string {
  if (bytes >= 1e9) return `${(bytes / 1e9).toFixed(1)} GB`;
  if (bytes >= 1e6) return `${(bytes / 1e6).toFixed(0)} MB`;
  return `${Math.round(bytes / 1e3)} KB`;
}

const HEALTH_COLOR: Record<string, string> = {
  healthy: "text-success bg-success/12",
  caution: "text-warning bg-warning/12",
  warning: "text-warning bg-warning/12",
  critical: "text-destructive bg-destructive/12",
};

const cardCls = "gap-0 p-5";

// Same 90/75 thresholds for every bar on the page. Progress has no indicator
// prop, so the fill colour is set on its indicator slot from the root.
function barColor(pct: number): string {
  return pct > 90
    ? "*:data-[slot=progress-indicator]:bg-destructive"
    : pct > 75
      ? "*:data-[slot=progress-indicator]:bg-warning"
      : "";
}

export default function HomePage() {
  const [analytics, setAnalytics] = useState<CompleteAnalytics | null>(null);
  const [metrics, setMetrics] = useState<SystemMetrics | null>(null);
  const [status, setStatus] = useState<AppStatus | null>(null);
  const [apStatus, setApStatus] = useState<APStatus | null>(null);
  const [wifiStatus, setWifiStatus] = useState<WifiStatus | null>(null);
  const [gadget, setGadget] = useState<GadgetState | null>(null);
  const [switching, setSwitching] = useState(false);
  const [loading, setLoading] = useState(true);
  // Everything below the banner is last-known-good data; without these two the
  // page renders minutes-old numbers as if they were live.
  const [lastSuccess, setLastSuccess] = useState<number | null>(null);
  const [unreachable, setUnreachable] = useState(false);
  const { showToast } = useToast();
  const confirm = useConfirm();

  const load = useCallback(async () => {
    if (document.hidden) return;
    // The connectivity card below is `xl:hidden`, and at xl SystemPanel already
    // polls these same three. Each of them forks nmcli/iw on the Pi, so only the
    // side that is actually rendering them pays for them.
    const showsConnectivity = !window.matchMedia("(min-width: 1280px)").matches;
    const [a, m, s, ap, wifi, g] = await Promise.allSettled([
      api.getDashboard(),
      api.getSystemMetrics(),
      api.getStatus(),
      showsConnectivity ? api.getAPStatus() : null,
      showsConnectivity ? api.getWifiStatus() : null,
      showsConnectivity ? api.getGadgetState() : null,
    ]);
    if (a.status === "fulfilled") setAnalytics(a.value);
    if (m.status === "fulfilled") setMetrics(m.value);
    if (s.status === "fulfilled") setStatus(s.value);
    if (ap.status === "fulfilled" && ap.value) setApStatus(ap.value);
    if (wifi.status === "fulfilled" && wifi.value) setWifiStatus(wifi.value);
    if (g.status === "fulfilled" && g.value) setGadget(g.value);

    // The skipped calls settle as fulfilled nulls; counting them would make the
    // device look reachable even when every real request failed.
    const ok = (showsConnectivity ? [a, m, s, ap, wifi, g] : [a, m, s]).some(
      (r) => r.status === "fulfilled",
    );
    if (ok) setLastSuccess(Date.now());
    setUnreachable(!ok);
    setLoading(false);
  }, []);

  useEffect(() => {
    load();
    const id = setInterval(load, 30_000);
    // A backgrounded tab must not keep waking the Pi, and coming back to it must
    // show fresh data rather than whatever was frozen on screen.
    const onVisibility = () => {
      if (!document.hidden) load();
    };
    // Crossing below xl reveals the connectivity card, whose data the wide-width
    // poll deliberately skipped — refetch now rather than show a false "AP off".
    const mql = window.matchMedia("(min-width: 1280px)");
    const onWidth = () => {
      if (!mql.matches) load();
    };
    document.addEventListener("visibilitychange", onVisibility);
    mql.addEventListener("change", onWidth);
    return () => {
      clearInterval(id);
      document.removeEventListener("visibilitychange", onVisibility);
      mql.removeEventListener("change", onWidth);
    };
  }, [load]);

  const switchMode = useCallback(
    async (mode: "present" | "edit") => {
      if (mode === "edit" && !(await confirm(EDIT_MODE_CONFIRM, { confirmLabel: "Switch to Edit mode" })))
        return;
      setSwitching(true);
      try {
        if (mode === "present") await api.switchToPresent();
        else await api.switchToEdit();
        setStatus(await api.getStatus());
      } catch (e) {
        showToast(e instanceof Error ? e.message : "Mode switch failed", false);
      }
      setSwitching(false);
    },
    [showToast, confirm],
  );

  if (loading) {
    return (
      <div className="flex min-h-full items-center justify-center">
        <div className="h-8 w-8 animate-spin rounded-full border-4 border-border border-t-primary" />
      </div>
    );
  }

  const health = analytics?.storage_health;
  const ramPct = metrics
    ? (metrics.ram.used_bytes / metrics.ram.total_bytes) * 100
    : 0;

  return (
    <div className="w-full space-y-6 p-6 lg:p-8">
      {unreachable && (
        <div className="flex items-center justify-between gap-3 rounded border border-warning/40 bg-warning/12 px-4 py-3">
          <p className="text-xs font-semibold text-warning">
            Device unreachable
            {lastSuccess && ` — showing data from ${new Date(lastSuccess).toLocaleTimeString()}`}
          </p>
          <Button
            variant="outline"
            size="sm"
            onClick={load}
            className="shrink-0 border-warning bg-transparent font-semibold text-warning hover:bg-warning/12 hover:text-warning dark:border-warning dark:bg-transparent"
          >
            Retry
          </Button>
        </div>
      )}

      <div>
        <h1 className="text-2xl font-bold text-foreground">Overview</h1>
        {lastSuccess && (
          <p className="mt-1 text-xs text-muted-foreground">
            Updated {new Date(lastSuccess).toLocaleTimeString()}
          </p>
        )}
      </div>

      {/* Health alerts — first, not three phone-screens down */}
      {health?.alerts && health.alerts.length > 0 && (
        <Card className={cn(cardCls, "ring-1 ring-warning/40")}>
          <h2 className="mb-3 text-sm font-semibold text-foreground">
            Health Alerts
          </h2>
          <ul className="space-y-1.5">
            {health.alerts.map((alert, i) => (
              <li key={i} className="text-xs text-secondary-foreground">
                · {alert}
              </li>
            ))}
          </ul>
        </Card>
      )}

      {/* Mode, connectivity and power — hidden on xl where SystemPanel is visible */}
      <Card className={cn("xl:hidden", cardCls)}>
        <div className="flex items-center justify-between">
          <div>
            <p className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
              USB Mode
            </p>
            <p className="mt-0.5 text-sm font-semibold text-foreground">
              {status?.mode_label ?? "—"}
            </p>
          </div>
          <div className="flex gap-2">
            {(["present", "edit"] as const).map((m) => (
              <button
                key={m}
                onClick={() => switchMode(m)}
                disabled={switching || status?.mode === m}
                className={`rounded px-4 py-2 text-xs font-semibold capitalize transition-all disabled:opacity-60 ${
                  status?.mode === m
                    ? m === "present"
                      ? "bg-success text-success-foreground"
                      : "bg-warning text-success-foreground"
                    : "border border-border text-secondary-foreground hover:border-primary hover:text-link"
                }`}
              >
                {m}
              </button>
            ))}
          </div>
        </div>
        <p className="mt-2 text-[11px] text-muted-foreground">
          Present: car records · Edit: manage files
        </p>

        {/* Connectivity: an unbound gadget with mode=present is the difference
            between "recording" and "the car cannot see the drive". */}
        <div className="mt-4 flex flex-wrap items-center gap-2 border-t border-muted pt-3">
          <StatusBadge
            active={!!apStatus?.active}
            activeLabel={`AP: ${apStatus?.ssid || "on"}`}
            inactiveLabel="AP off"
          />
          <StatusBadge
            active={!!wifiStatus?.connection?.connected}
            activeLabel={`WiFi: ${wifiStatus?.connection?.ssid || "on"}`}
            inactiveLabel="WiFi off"
          />
          {wifiStatus?.connection?.connected && wifiStatus.connection.signal != null && (
            <SignalStrength rssi={wifiStatus.connection.signal} />
          )}
          <StatusBadge
            active={!!gadget?.gadget_present}
            activeLabel="USB bound"
            inactiveLabel="USB unbound"
          />
        </div>

        <div className="mt-4 border-t border-muted pt-3">
          <span className="text-xs font-medium tracking-wider text-muted-foreground">
            Power
          </span>
          <PowerControls />
        </div>
      </Card>

      {/* Storage */}
      {analytics?.partition_usage && analytics.partition_usage.length > 0 && (
        <Card className={cardCls}>
          <div className="mb-4 flex items-center justify-between">
            <h2 className="text-sm font-semibold text-foreground">Storage</h2>
            {health && (
              <Badge className={cn("h-auto rounded text-[11px] font-semibold capitalize", HEALTH_COLOR[health.status])}>
                {health.status}
              </Badge>
            )}
          </div>
          <div className="space-y-4">
            {analytics.partition_usage.map((p) => (
              <div key={p.name}>
                <div className="mb-1.5 flex items-center justify-between text-xs">
                  <span className="font-medium text-foreground">{p.label}</span>
                  <span className="tabular-nums text-muted-foreground">
                    {fmt(p.used_bytes)} / {fmt(p.total_bytes)}
                  </span>
                </div>
                <Progress
                  value={Math.min(100, p.percent_used)}
                  className={cn("h-1.5", barColor(p.percent_used))}
                />
                <p className="mt-0.5 text-right text-[11px] tabular-nums text-muted-foreground">
                  {p.percent_used.toFixed(0)}% · {fmt(p.free_bytes)} free
                </p>
              </div>
            ))}
          </div>
        </Card>
      )}

      {/* Clips + System side by side */}
      <div className="grid gap-6 sm:grid-cols-2">
        {analytics?.video_statistics && analytics.video_statistics.length > 0 && (
          <Card className={cardCls}>
            <h2 className="mb-4 text-sm font-semibold text-foreground">Clips</h2>
            <div className="divide-y divide-muted">
              {analytics.video_statistics.map((s) => (
                <div key={s.folder} className="flex items-center justify-between py-2 text-xs">
                  <span className="text-secondary-foreground">{s.folder}</span>
                  <span className="tabular-nums text-muted-foreground">
                    {s.count} clip{s.count !== 1 ? "s" : ""} · {fmt(s.size_bytes)}
                  </span>
                </div>
              ))}
            </div>
          </Card>
        )}

        {metrics && (
          <Card className={cardCls}>
            <h2 className="mb-4 text-sm font-semibold text-foreground">System</h2>
            <div className="space-y-4">
              <UsageBar
                label="CPU"
                pct={metrics.cpu.usage_percent}
                suffix={metrics.cpu.temp_c != null ? `${metrics.cpu.temp_c.toFixed(0)}°C` : undefined}
              />
              <UsageBar
                label="RAM"
                pct={ramPct}
                suffix={`${fmt(metrics.ram.used_bytes)} / ${fmt(metrics.ram.total_bytes)}`}
              />
              {metrics.power.watts != null && (
                <div className="flex items-center justify-between text-xs">
                  <span className="text-secondary-foreground">Power</span>
                  <span className="tabular-nums text-muted-foreground">
                    {metrics.power.watts.toFixed(1)} W
                  </span>
                </div>
              )}
            </div>
          </Card>
        )}
      </div>
    </div>
  );
}

function UsageBar({
  label,
  pct,
  suffix,
}: {
  label: string;
  pct: number;
  suffix?: string;
}) {
  return (
    <div>
      <div className="mb-1 flex items-center justify-between text-xs">
        <span className="text-secondary-foreground">{label}</span>
        <span className="tabular-nums text-muted-foreground">
          {suffix ?? `${pct.toFixed(0)}%`}
        </span>
      </div>
      {/* Same 90/75 thresholds as the storage bars above — two bars on one page
          disagreeing on "red" is worse than either threshold being wrong. */}
      <Progress value={Math.min(100, pct)} className={cn("h-1.5", barColor(pct))} />
    </div>
  );
}
