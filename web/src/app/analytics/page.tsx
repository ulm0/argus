"use client";

import { useEffect, useState, useCallback } from "react";
import * as api from "@/lib/api";
import type {
  CompleteAnalytics,
  PartitionUsage,
  VideoStats,
  FsckMode,
  FsckStatus,
  FsckCheckResult,
  SystemMetrics,
} from "@/lib/types";
import { useToast } from "@/components/Toast";
import { useConfirm } from "@/components/ConfirmDialog";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Progress } from "@/components/ui/progress";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { cn } from "@/lib/utils";

// System metrics are cheap and change constantly; everything else on this page
// is a disk walk, so only the metrics are polled.
const METRICS_POLL_MS = 10_000;

function formatBytes(bytes: number): string {
  if (bytes === 0) return "0 B";
  const k = 1024;
  const sizes = ["B", "KB", "MB", "GB", "TB"];
  const i = Math.floor(Math.log(bytes) / Math.log(k));
  return `${(bytes / Math.pow(k, i)).toFixed(1)} ${sizes[i]}`;
}

function formatDate(ts: string): string {
  if (!ts) return "—";
  try {
    return new Date(ts).toLocaleString(undefined, { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" });
  } catch {
    return ts;
  }
}

function formatCpuCapacity(mhz?: number): string {
  if (!mhz || mhz <= 0) return "N/A";
  if (mhz >= 1000) return `${(mhz / 1000).toFixed(1)} GHz`;
  return `${mhz.toFixed(0)} MHz`;
}

const HEALTH_STYLES: Record<string, { bg: string; text: string; dot: string }> = {
  healthy: { bg: "bg-success/12", text: "text-success", dot: "bg-success" },
  caution: { bg: "bg-warning/12", text: "text-warning", dot: "bg-warning" },
  warning: { bg: "bg-warning/12", text: "text-warning", dot: "bg-warning" },
  critical: { bg: "bg-destructive/12", text: "text-destructive", dot: "bg-destructive" },
};

export default function AnalyticsPage() {
  const [dashboard, setDashboard] = useState<CompleteAnalytics | null>(null);
  const [fsckStatus, setFsckStatus] = useState<FsckStatus | null>(null);
  const [fsckHistory, setFsckHistory] = useState<FsckCheckResult[]>([]);
  const [systemMetrics, setSystemMetrics] = useState<SystemMetrics | null>(null);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [metricsAt, setMetricsAt] = useState<number | null>(null);
  const [fsckRunning, setFsckRunning] = useState(false);
  const { showToast } = useToast();
  const confirm = useConfirm();

  const loadAll = useCallback(async () => {
    setRefreshing(true);
    const [analytics, system, fsck, history] = await Promise.allSettled([
      api.getDashboard(),
      api.getSystemMetrics(),
      api.getFsckStatus(),
      api.getFsckHistory(),
    ]);
    if (analytics.status === "fulfilled") setDashboard(analytics.value);
    if (system.status === "fulfilled") {
      setSystemMetrics(system.value);
      setMetricsAt(Date.now());
    }
    if (fsck.status === "fulfilled") {
      setFsckStatus(fsck.value);
      setFsckRunning(fsck.value.running);
    }
    if (history.status === "fulfilled") setFsckHistory(history.value.history || []);
    if (analytics.status === "rejected") {
      // Keep whatever was already on screen — a failed refresh on a flaky link
      // is no reason to throw away numbers the user is reading.
      showToast(
        analytics.reason instanceof Error ? analytics.reason.message : "Failed to load analytics",
        false,
      );
    }
    setLoading(false);
    setRefreshing(false);
  }, [showToast]);

  useEffect(() => { loadAll(); }, [loadAll]);

  useEffect(() => {
    const id = setInterval(async () => {
      // A backgrounded tab on a parked car shouldn't keep waking the Pi.
      if (document.hidden) return;
      try {
        setSystemMetrics(await api.getSystemMetrics());
        setMetricsAt(Date.now());
      } catch { /* transient — the next tick retries */ }
    }, METRICS_POLL_MS);
    return () => clearInterval(id);
  }, []);

  useEffect(() => {
    if (!fsckRunning) return;
    const interval = setInterval(async () => {
      try {
        const status = await api.getFsckStatus();
        setFsckStatus(status);
        if (!status.running) {
          setFsckRunning(false);
          showToast("Filesystem check completed");
          const history = await api.getFsckHistory();
          setFsckHistory(history.history || []);
        }
      } catch { /* polling error */ }
    }, 3000);
    return () => clearInterval(interval);
  }, [fsckRunning, showToast]);

  const handleStartFsck = async (partitions: string[] | undefined, mode: FsckMode) => {
    // Repair writes non-interactive fixes to a filesystem holding evidence, and
    // its button sits next to the read-only Quick Check.
    if (
      mode === "repair" &&
      !(await confirm(
        `Run repair on ${partitions?.join(", ") ?? "all partitions"}? This writes fixes to the filesystem and can take several minutes.`,
        { confirmLabel: "Run repair" },
      ))
    ) {
      return;
    }
    try {
      await api.startFsck(partitions, mode);
      showToast(`${mode === "repair" ? "Repair" : "Check"} started`);
      setFsckRunning(true);
      setFsckStatus(await api.getFsckStatus());
    } catch (e) {
      showToast(e instanceof Error ? e.message : "Failed", false);
    }
  };

  const handleCancelFsck = async () => {
    try {
      await api.cancelFsck();
      showToast("Check cancelled");
      setFsckRunning(false);
      setFsckStatus(await api.getFsckStatus());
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

  // The storage walk can fail on its own while the fsck endpoints answer fine,
  // so a null dashboard degrades the page instead of replacing it.
  const health = dashboard?.storage_health;
  const style = HEALTH_STYLES[health?.status ?? ""] || HEALTH_STYLES.healthy;
  const alerts = health?.alerts ?? [];
  const recommendations = health?.recommendations ?? [];
  const partitionUsage = dashboard?.partition_usage ?? [];
  const videoStatistics = dashboard?.video_statistics ?? [];
  const folderBreakdown = dashboard?.folder_breakdown ?? [];

  return (
    <div className="w-full space-y-6 p-6 lg:p-8">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h1 className="text-2xl font-bold text-foreground">Storage Analytics</h1>
        <Button
          variant="outline"
          onClick={loadAll}
          disabled={refreshing}
          className="text-secondary-foreground"
        >
          {refreshing ? "Refreshing…" : "Refresh"}
        </Button>
      </div>

      {!dashboard && (
        <Card className="items-center justify-center gap-4 p-12">
          <p className="text-destructive">Could not load storage analytics.</p>
          <Button onClick={loadAll} disabled={refreshing}>
            {refreshing ? "Retrying…" : "Retry"}
          </Button>
        </Card>
      )}

      {/* Raspberry Pi System Stats */}
      {systemMetrics && (
        <Card className="gap-0 p-6">
          <div className="flex flex-wrap items-baseline justify-between gap-2">
            <h2 className="text-lg font-semibold text-foreground">Raspberry Pi System</h2>
            {metricsAt && (
              <span className="text-xs text-muted-foreground">
                Updated {new Date(metricsAt).toLocaleTimeString()}
              </span>
            )}
          </div>
          <div className="mt-4 grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3">
            <div className="rounded bg-muted p-4">
              <p className="text-xs text-muted-foreground">CPU Usage</p>
              <p className="mt-1 text-2xl font-bold text-foreground">
                {systemMetrics.cpu.usage_percent.toFixed(1)}%
              </p>
              <p className="mt-1 text-xs text-muted-foreground">{systemMetrics.cpu.cores} cores</p>
            </div>

            <div className="rounded bg-muted p-4">
              <p className="text-xs text-muted-foreground">CPU Capacity</p>
              <p className="mt-1 text-2xl font-bold text-foreground">
                {formatCpuCapacity(systemMetrics.cpu.capacity_mhz)}
              </p>
              <p className="mt-1 text-xs text-muted-foreground">
                Temp: {systemMetrics.cpu.temp_c ? `${systemMetrics.cpu.temp_c.toFixed(1)} °C` : "N/A"}
              </p>
            </div>

            {systemMetrics.power.watts !== undefined && (
              <div className="rounded bg-muted p-4">
                <p className="text-xs text-muted-foreground">Power Draw</p>
                <p className="mt-1 text-2xl font-bold text-foreground">
                  {systemMetrics.power.watts.toFixed(2)} W
                </p>
                <p className="mt-1 text-xs text-muted-foreground">Device sensor dependent</p>
              </div>
            )}

            <div className="rounded bg-muted p-4">
              <p className="text-xs text-muted-foreground">RAM</p>
              <p className="mt-1 text-2xl font-bold text-foreground">
                {formatBytes(systemMetrics.ram.used_bytes)} / {formatBytes(systemMetrics.ram.total_bytes)}
              </p>
              <Progress
                value={systemMetrics.ram.total_bytes > 0 ? (systemMetrics.ram.used_bytes / systemMetrics.ram.total_bytes) * 100 : 0}
                className="mt-2 h-3 bg-border"
              />
            </div>
          </div>
        </Card>
      )}

      {/* Health Card */}
      {dashboard && (
      <Card className={cn("gap-0 p-6", style.bg)}>
        <div className="flex items-center gap-3">
          <span className={`h-3 w-3 rounded-full ${style.dot}`} />
          <h2 className={`text-lg font-bold capitalize ${style.text}`}>{health?.status}</h2>
          <span className={`ml-auto text-sm ${style.text}`}>Score: {health?.score}/100</span>
        </div>
        {alerts.length > 0 && (
          <ul className="mt-3 space-y-1">
            {alerts.map((a, i) => (
              <li key={i} className={`text-xs ${style.text} opacity-80`}>&bull; {a}</li>
            ))}
          </ul>
        )}
        {recommendations.length > 0 && (
          <div className="mt-3">
            <p className={`text-xs font-semibold ${style.text}`}>Recommendations:</p>
            <ul className="mt-1 space-y-0.5">
              {recommendations.map((r, i) => (
                <li key={i} className={`text-xs ${style.text} opacity-70`}>&rarr; {r}</li>
              ))}
            </ul>
          </div>
        )}
      </Card>
      )}

      {/* Recording Estimate */}
      {dashboard?.recording_estimate && Object.keys(dashboard.recording_estimate).length > 0 && (
        <Card size="sm" className="gap-0 p-4">
          <span className="text-sm text-muted-foreground">Estimated recording time remaining</span>
          <div className="mt-2 grid grid-cols-2 gap-4 sm:grid-cols-3">
            {Object.entries(dashboard.recording_estimate).map(([key, hours]) => (
              <div key={key}>
                <p className="text-xs text-muted-foreground capitalize">{key}</p>
                <p className="text-xl font-bold text-foreground">{(hours as number).toFixed(1)}h</p>
              </div>
            ))}
          </div>
        </Card>
      )}

      {/* Partition Usage */}
      {dashboard && (
      <Card className="gap-0 p-6">
        <h2 className="text-lg font-semibold text-foreground">Partition Usage</h2>
        <div className="mt-4 space-y-4">
          {partitionUsage.map((p: PartitionUsage) => (
            <div key={p.name}>
              <div className="flex items-center justify-between text-sm">
                <span className="font-medium text-foreground">{p.label || p.name}</span>
                <span className="text-muted-foreground">{formatBytes(p.used_bytes)} / {formatBytes(p.total_bytes)} <span className="ml-2 text-xs">({p.percent_used.toFixed(1)}%)</span></span>
              </div>
              <Progress
                value={p.percent_used}
                className={cn(
                  "mt-1.5 h-3 bg-border",
                  p.percent_used > 90
                    ? "*:data-[slot=progress-indicator]:bg-destructive"
                    : p.percent_used > 70 && "*:data-[slot=progress-indicator]:bg-warning",
                )}
              />
              <p className="mt-1 text-xs text-muted-foreground">{formatBytes(p.free_bytes)} free</p>
            </div>
          ))}
        </div>
      </Card>
      )}

      {/* Video Stats */}
      {videoStatistics.length > 0 && (
        <Card className="gap-0 p-6">
          <h2 className="text-lg font-semibold text-foreground">Video Statistics</h2>
          <div className="mt-4">
            <Table className="text-left">
              <TableHeader>
                <TableRow className="border-border hover:bg-transparent">
                  <TableHead className="h-auto px-0 pb-2 pr-4 text-muted-foreground">Folder</TableHead>
                  <TableHead className="h-auto px-0 pb-2 pr-4 text-right text-muted-foreground">Events</TableHead>
                  <TableHead className="h-auto px-0 pb-2 text-right text-muted-foreground">Size</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {videoStatistics.map((vs: VideoStats) => (
                  <TableRow key={vs.folder} className="border-border hover:bg-transparent">
                    <TableCell className="px-0 py-2 pr-4 font-medium text-foreground">{vs.folder}</TableCell>
                    <TableCell className="px-0 py-2 pr-4 text-right tabular-nums text-secondary-foreground">{vs.count}</TableCell>
                    <TableCell className="px-0 py-2 text-right tabular-nums text-secondary-foreground">{formatBytes(vs.size_bytes)}</TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
        </Card>
      )}

      {/* Folder Breakdown */}
      {folderBreakdown.length > 0 && (
        <Card className="gap-0 p-6">
          <h2 className="text-lg font-semibold text-foreground">Folder Breakdown</h2>
          <div className="mt-4 space-y-2">
            {folderBreakdown.map((fb) => (
              <div key={fb.name}>
                <div className="flex items-center justify-between text-sm">
                  <span className="text-foreground">{fb.name}</span>
                  <span className="flex items-center gap-2 text-muted-foreground">
                    <span>{fb.count} items</span>
                    <span>{fb.size_mb.toFixed(1)} MB</span>
                    <Badge className={cn("h-auto rounded px-1.5 py-0.5", fb.priority === "high" ? "bg-destructive/12 text-destructive" : fb.priority === "medium" ? "bg-warning/12 text-warning" : "bg-muted text-muted-foreground")}>
                      {fb.priority}
                    </Badge>
                  </span>
                </div>
              </div>
            ))}
          </div>
        </Card>
      )}

      {/* Fsck Controls */}
      <Card className="gap-0 p-6">
        <div className="flex items-baseline justify-between gap-4">
          <h2 className="text-lg font-semibold text-foreground">Filesystem Check</h2>
          <p className="text-xs text-muted-foreground">
            Quick = read-only verification · Repair = applies non-interactive fixes
          </p>
        </div>

        {fsckStatus?.running && (
          <div className="mt-4 rounded-sm bg-primary/10 p-4">
            <div className="flex items-center justify-between">
              <p className="text-sm font-medium text-primary">
                Running on {fsckStatus.partition || "…"}
              </p>
              <Button
                variant="ghost"
                size="sm"
                onClick={handleCancelFsck}
                className="bg-destructive/12 text-sm text-destructive hover:bg-destructive/12 hover:text-destructive hover:opacity-80"
              >
                Cancel
              </Button>
            </div>
          </div>
        )}

        {/* Per-partition controls */}
        <div className="mt-4 space-y-2">
          {partitionUsage.map((p) => (
            <div key={p.name} className="flex flex-wrap items-center justify-between gap-3 rounded-sm bg-muted px-3 py-2">
              <div className="text-sm">
                <span className="font-medium text-foreground">{p.label || p.name}</span>
                <span className="ml-2 text-xs text-muted-foreground">{p.name}</span>
              </div>
              <div className="flex gap-2">
                <Button
                  size="sm"
                  onClick={() => handleStartFsck([p.name], "quick")}
                  disabled={fsckRunning}
                  className="shadow-sm"
                >
                  Quick Check
                </Button>
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() => handleStartFsck([p.name], "repair")}
                  disabled={fsckRunning}
                  className="text-secondary-foreground"
                >
                  Repair
                </Button>
              </div>
            </div>
          ))}
        </div>

        {/* All-partitions controls */}
        <div className="mt-4 flex flex-wrap gap-3 border-t border-border pt-4">
          <Button onClick={() => handleStartFsck(undefined, "quick")} disabled={fsckRunning} className="shadow-sm">
            Quick Check (all)
          </Button>
          <Button variant="outline" onClick={() => handleStartFsck(undefined, "repair")} disabled={fsckRunning} className="text-secondary-foreground">
            Repair (all)
          </Button>
        </div>

        {fsckHistory.length > 0 && (
          <div className="mt-6">
            <h3 className="text-sm font-semibold text-secondary-foreground">History</h3>
            <div className="mt-2 space-y-2">
              {fsckHistory.slice().reverse().slice(0, 10).map((h, i) => {
                const detail = (h.output || "").trim() || h.error || "";
                return (
                  <details key={i} className="group rounded-sm bg-muted px-3 py-2 text-sm">
                    <summary className="flex cursor-pointer list-none items-center justify-between gap-3">
                      <div className="flex flex-wrap items-baseline gap-2">
                        <span className="font-medium text-foreground">{h.partition}</span>
                        {h.fs_type && (
                          <Badge className="h-auto rounded bg-muted px-1.5 py-0.5 text-[10px] font-normal uppercase tracking-wide text-muted-foreground">
                            {h.fs_type}
                          </Badge>
                        )}
                        {h.mode && (
                          <Badge className="h-auto rounded bg-muted px-1.5 py-0.5 text-[10px] font-normal uppercase tracking-wide text-muted-foreground">
                            {h.mode}
                          </Badge>
                        )}
                        <span className="text-xs text-muted-foreground">{formatDate(h.started_at)}</span>
                      </div>
                      <div className="flex items-center gap-2">
                        <span className="text-[10px] tabular-nums text-muted-foreground">
                          exit {h.exit_code}
                        </span>
                        <Badge className={cn("h-auto rounded px-2 py-0.5", h.status === "done" ? "bg-success/12 text-success" : h.status === "failed" ? "bg-destructive/12 text-destructive" : "bg-muted text-muted-foreground")}>
                          {h.status}
                        </Badge>
                        <span className="text-xs text-muted-foreground transition-transform group-open:rotate-180">▾</span>
                      </div>
                    </summary>
                    {detail ? (
                      <pre className="mt-2 max-h-64 overflow-auto whitespace-pre-wrap break-words rounded bg-black/30 p-2 text-[11px] leading-snug text-secondary-foreground">
                        {detail}
                      </pre>
                    ) : (
                      <p className="mt-2 text-xs italic text-muted-foreground">No output captured.</p>
                    )}
                  </details>
                );
              })}
            </div>
          </div>
        )}
      </Card>
    </div>
  );
}
