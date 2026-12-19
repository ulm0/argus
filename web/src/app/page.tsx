"use client";

import { useEffect, useState, useCallback } from "react";
import * as api from "@/lib/api";
import PowerControls from "@/components/PowerControls";
import { EDIT_MODE_CONFIRM } from "@/components/EditModeBanner";
import { StatusBadge, SignalStrength, ModeBadge } from "@/components/SystemPanel";
import PageHeader from "@/components/PageHeader";
import { TriangleAlert } from "lucide-react";
import { useToast } from "@/components/Toast";
import { useConfirm } from "@/components/ConfirmDialog";
import { Button } from "@/components/ui/button";
import { Card, CardDescription, CardTitle } from "@/components/ui/card";
import { Alert, AlertAction, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Skeleton } from "@/components/ui/skeleton";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import { Badge } from "@/components/ui/badge";
import { Progress } from "@/components/ui/progress";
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

const HEALTH_VARIANT: Record<string, "success" | "warning" | "destructive"> = {
  healthy: "success",
  caution: "warning",
  warning: "warning",
  critical: "destructive",
};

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
      <div className="space-y-5 p-5 lg:p-8">
        <PageHeader title="Home" />
        <Skeleton className="h-40 rounded-2xl" />
        <Skeleton className="h-56 rounded-2xl" />
      </div>
    );
  }

  const health = analytics?.storage_health;
  const ramPct = metrics
    ? (metrics.ram.used_bytes / metrics.ram.total_bytes) * 100
    : 0;
  const modeValue = status?.mode === "present" || status?.mode === "edit" ? status.mode : "";

  return (
    <div className="w-full space-y-5 p-5 lg:p-8">
      <PageHeader
        title="Home"
        description={lastSuccess ? `Updated ${new Date(lastSuccess).toLocaleTimeString()}` : "Your Pi at a glance"}
      />

      {unreachable && (
        <Alert variant="warning">
          <TriangleAlert />
          <AlertTitle>Device unreachable</AlertTitle>
          <AlertDescription>
            {lastSuccess
              ? `Showing data from ${new Date(lastSuccess).toLocaleTimeString()}.`
              : "No data has loaded yet."}
          </AlertDescription>
          <AlertAction>
            <Button variant="outline" size="sm" onClick={load}>
              Retry
            </Button>
          </AlertAction>
        </Alert>
      )}

      {/* Health alerts — first, not three phone-screens down */}
      {health?.alerts && health.alerts.length > 0 && (
        <Alert variant="warning">
          <TriangleAlert />
          <AlertTitle>Health alerts</AlertTitle>
          <AlertDescription>
            <ul className="list-disc space-y-1 pl-4">
              {health.alerts.map((alert, i) => (
                <li key={i}>{alert}</li>
              ))}
            </ul>
          </AlertDescription>
        </Alert>
      )}

      {/* Mode, connectivity and power — hidden on xl where SystemPanel is visible */}
      <Card className="gap-4 px-5 xl:hidden" size="sm">
        <div className="flex items-center justify-between gap-3">
          <div>
            <CardTitle>USB mode</CardTitle>
            <CardDescription>Present: the car records. Edit: manage files.</CardDescription>
          </div>
          {status && <ModeBadge mode={status.mode} label={status.mode_label} />}
        </div>
        <ToggleGroup
          type="single"
          variant="outline"
          spacing={0}
          value={modeValue}
          onValueChange={(v) => {
            if ((v === "present" || v === "edit") && v !== status?.mode) switchMode(v);
          }}
          disabled={switching}
          aria-label="USB mode"
          className="w-full"
        >
          <ToggleGroupItem value="present" className="flex-1">Present</ToggleGroupItem>
          <ToggleGroupItem value="edit" className="flex-1">Edit</ToggleGroupItem>
        </ToggleGroup>

        {/* Connectivity: an unbound gadget with mode=present is the difference
            between "recording" and "the car cannot see the drive". */}
        <div className="flex flex-wrap items-center gap-2 border-t border-border pt-4">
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

        <div className="border-t border-border pt-4">
          <span className="text-[15px] font-bold text-foreground">Power</span>
          <PowerControls />
        </div>
      </Card>

      {/* Storage */}
      {analytics?.partition_usage && analytics.partition_usage.length > 0 && (
        <Card size="sm" className="gap-4 px-5">
          <div className="flex items-center justify-between gap-3">
            <CardTitle>Storage</CardTitle>
            {health && (
              <Badge variant={HEALTH_VARIANT[health.status] ?? "secondary"} className="capitalize">
                {health.status}
              </Badge>
            )}
          </div>
          <div className="space-y-5">
            {analytics.partition_usage.map((p) => (
              <div key={p.name}>
                <div className="mb-2 flex items-baseline justify-between gap-3">
                  <span className="text-[15px] font-semibold text-foreground">{p.label}</span>
                  <span className="text-sm text-muted-foreground">
                    {fmt(p.used_bytes)} / {fmt(p.total_bytes)}
                  </span>
                </div>
                <Progress
                  value={Math.min(100, p.percent_used)}
                  aria-label={`${p.label} used`}
                  className={barColor(p.percent_used)}
                />
                <p className="mt-1.5 text-right text-sm text-muted-foreground">
                  {p.percent_used.toFixed(0)}% · {fmt(p.free_bytes)} free
                </p>
              </div>
            ))}
          </div>
        </Card>
      )}

      {/* Clips + System side by side */}
      <div className="grid gap-5 sm:grid-cols-2">
        {analytics?.video_statistics && analytics.video_statistics.length > 0 && (
          <Card size="sm" className="gap-2 px-5">
            <CardTitle>Clips</CardTitle>
            <div className="divide-y divide-border">
              {analytics.video_statistics.map((s) => (
                <div key={s.folder} className="flex items-center justify-between gap-3 py-2.5">
                  <span className="text-[15px] font-medium text-foreground">{s.folder}</span>
                  <span className="text-sm text-muted-foreground">
                    {s.count} clip{s.count !== 1 ? "s" : ""} · {fmt(s.size_bytes)}
                  </span>
                </div>
              ))}
            </div>
          </Card>
        )}

        {metrics && (
          <Card size="sm" className="gap-4 px-5">
            <CardTitle>System</CardTitle>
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
                <div className="flex items-center justify-between">
                  <span className="text-[15px] font-medium text-foreground">Power</span>
                  <span className="text-sm text-muted-foreground">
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
      <div className="mb-2 flex items-center justify-between">
        <span className="text-[15px] font-medium text-foreground">{label}</span>
        <span className="text-sm text-muted-foreground">
          {suffix ?? `${pct.toFixed(0)}%`}
        </span>
      </div>
      {/* Same 90/75 thresholds as the storage bars above — two bars on one page
          disagreeing on "red" is worse than either threshold being wrong. */}
      <Progress value={Math.min(100, pct)} aria-label={`${label} usage`} className={barColor(pct)} />
    </div>
  );
}
