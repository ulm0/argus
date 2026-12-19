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
import { ArrowRight, ChevronDown, CircleAlert, LoaderCircle, RefreshCw } from "lucide-react";
import PageHeader from "@/components/PageHeader";
import { Alert, AlertAction, AlertTitle } from "@/components/ui/alert";
import { Card, CardAction, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@/components/ui/collapsible";
import { Skeleton } from "@/components/ui/skeleton";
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

const HEALTH_VARIANT: Record<string, "success" | "warning" | "destructive"> = {
  healthy: "success",
  caution: "warning",
  warning: "warning",
  critical: "destructive",
};

const PRIORITY_VARIANT: Record<string, "destructive" | "warning" | "secondary"> = {
  high: "destructive",
  medium: "warning",
};

const FSCK_VARIANT: Record<string, "success" | "destructive"> = {
  done: "success",
  failed: "destructive",
};

function Metric({ label, value, note, children }: { label: string; value: React.ReactNode; note?: React.ReactNode; children?: React.ReactNode }) {
  return (
    <div className="rounded-xl bg-muted p-4">
      <p className="text-sm font-semibold text-muted-foreground">{label}</p>
      <p className="mt-1 text-2xl font-extrabold tracking-[-0.01em] text-foreground">{value}</p>
      {note && <p className="mt-1 text-sm text-muted-foreground">{note}</p>}
      {children}
    </div>
  );
}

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

  const header = (
    <PageHeader
      title="Analytics"
      description="Storage, recording time and filesystem health"
      actions={
        <Button variant="outline" size="sm" onClick={loadAll} disabled={refreshing || loading} className="bg-card/70">
          <RefreshCw className={cn(refreshing && "animate-spin")} />
          {refreshing ? "Refreshing…" : "Refresh"}
        </Button>
      }
    />
  );

  if (loading) {
    return (
      <div className="w-full space-y-5 p-5 lg:p-8">
        {header}
        <Skeleton className="h-48 rounded-2xl" />
        <Skeleton className="h-28 rounded-2xl" />
        <Skeleton className="h-56 rounded-2xl" />
      </div>
    );
  }

  // The storage walk can fail on its own while the fsck endpoints answer fine,
  // so a null dashboard degrades the page instead of replacing it.
  const health = dashboard?.storage_health;
  const healthVariant = HEALTH_VARIANT[health?.status ?? ""] ?? "success";
  const alerts = health?.alerts ?? [];
  const recommendations = health?.recommendations ?? [];
  const partitionUsage = dashboard?.partition_usage ?? [];
  const videoStatistics = dashboard?.video_statistics ?? [];
  const folderBreakdown = dashboard?.folder_breakdown ?? [];

  return (
    <div className="w-full space-y-5 p-5 lg:p-8">
      {header}

      {!dashboard && (
        <Alert variant="destructive">
          <CircleAlert />
          <AlertTitle>Could not load storage analytics.</AlertTitle>
          <AlertAction>
            <Button size="sm" variant="outline" onClick={loadAll} disabled={refreshing}>
              {refreshing ? "Retrying…" : "Retry"}
            </Button>
          </AlertAction>
        </Alert>
      )}

      {/* Health */}
      {dashboard && (
        <Card>
          <CardHeader>
            <CardTitle>Storage health</CardTitle>
            <CardDescription>Score: {health?.score}/100</CardDescription>
            <CardAction>
              <Badge variant={healthVariant} className="capitalize">
                <span aria-hidden className="size-1.5 rounded-full bg-current" />
                {health?.status}
              </Badge>
            </CardAction>
          </CardHeader>
          {(alerts.length > 0 || recommendations.length > 0) && (
            <CardContent className="space-y-3 text-[15px]">
              {alerts.length > 0 && (
                <ul className="list-disc space-y-1 pl-5 text-foreground">
                  {alerts.map((a, i) => (
                    <li key={i}>{a}</li>
                  ))}
                </ul>
              )}
              {recommendations.length > 0 && (
                <div>
                  <p className="font-semibold text-foreground">Recommendations:</p>
                  <ul className="mt-1 space-y-1 text-muted-foreground">
                    {recommendations.map((r, i) => (
                      <li key={i} className="flex gap-2">
                        <ArrowRight className="mt-0.5 size-4 shrink-0" />
                        {r}
                      </li>
                    ))}
                  </ul>
                </div>
              )}
            </CardContent>
          )}
        </Card>
      )}

      {/* Recording Estimate */}
      {dashboard?.recording_estimate && Object.keys(dashboard.recording_estimate).length > 0 && (
        <Card>
          <CardHeader>
            <CardTitle>Estimated recording time remaining</CardTitle>
          </CardHeader>
          <CardContent className="grid grid-cols-2 gap-3 sm:grid-cols-3">
            {Object.entries(dashboard.recording_estimate).map(([key, hours]) => (
              <Metric key={key} label={key.charAt(0).toUpperCase() + key.slice(1)} value={`${(hours as number).toFixed(1)}h`} />
            ))}
          </CardContent>
        </Card>
      )}

      {/* Partition Usage */}
      {dashboard && (
        <Card>
          <CardHeader>
            <CardTitle>Partition usage</CardTitle>
          </CardHeader>
          <CardContent className="space-y-5">
            {partitionUsage.map((p: PartitionUsage) => (
              <div key={p.name}>
                <div className="flex flex-wrap items-baseline justify-between gap-x-3 text-[15px]">
                  <span className="font-semibold text-foreground">{p.label || p.name}</span>
                  <span className="text-muted-foreground">
                    {formatBytes(p.used_bytes)} / {formatBytes(p.total_bytes)} ({p.percent_used.toFixed(1)}%)
                  </span>
                </div>
                <Progress
                  value={p.percent_used}
                  aria-label={`${p.label || p.name} usage`}
                  className={cn(
                    "mt-2",
                    p.percent_used > 90
                      ? "*:data-[slot=progress-indicator]:bg-destructive"
                      : p.percent_used > 70 && "*:data-[slot=progress-indicator]:bg-warning",
                  )}
                />
                <p className="mt-1.5 text-sm text-muted-foreground">{formatBytes(p.free_bytes)} free</p>
              </div>
            ))}
          </CardContent>
        </Card>
      )}

      {/* Raspberry Pi System Stats */}
      {systemMetrics && (
        <Card>
          <CardHeader>
            <CardTitle>Raspberry Pi system</CardTitle>
            {metricsAt && (
              <CardDescription>Updated {new Date(metricsAt).toLocaleTimeString()}</CardDescription>
            )}
          </CardHeader>
          <CardContent className="grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-4">
            <Metric
              label="CPU usage"
              value={`${systemMetrics.cpu.usage_percent.toFixed(1)}%`}
              note={`${systemMetrics.cpu.cores} cores`}
            />
            <Metric
              label="CPU capacity"
              value={formatCpuCapacity(systemMetrics.cpu.capacity_mhz)}
              note={`Temp: ${systemMetrics.cpu.temp_c ? `${systemMetrics.cpu.temp_c.toFixed(1)} °C` : "N/A"}`}
            />
            {systemMetrics.power.watts !== undefined && (
              <Metric label="Power draw" value={`${systemMetrics.power.watts.toFixed(2)} W`} note="Device sensor dependent" />
            )}
            <Metric
              label="RAM"
              value={`${formatBytes(systemMetrics.ram.used_bytes)} / ${formatBytes(systemMetrics.ram.total_bytes)}`}
            >
              <Progress
                value={systemMetrics.ram.total_bytes > 0 ? (systemMetrics.ram.used_bytes / systemMetrics.ram.total_bytes) * 100 : 0}
                aria-label="RAM usage"
                className="mt-3 bg-card"
              />
            </Metric>
          </CardContent>
        </Card>
      )}

      {/* Video Stats */}
      {videoStatistics.length > 0 && (
        <Card>
          <CardHeader>
            <CardTitle>Video statistics</CardTitle>
          </CardHeader>
          <CardContent>
            <Table className="text-[15px]">
              <TableHeader>
                <TableRow className="hover:bg-transparent">
                  <TableHead className="pl-0 font-semibold text-muted-foreground">Folder</TableHead>
                  <TableHead className="text-right font-semibold text-muted-foreground">Events</TableHead>
                  <TableHead className="pr-0 text-right font-semibold text-muted-foreground">Size</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {videoStatistics.map((vs: VideoStats) => (
                  <TableRow key={vs.folder} className="hover:bg-transparent">
                    <TableCell className="py-2.5 pl-0 font-semibold text-foreground">{vs.folder}</TableCell>
                    <TableCell className="py-2.5 text-right text-muted-foreground">{vs.count}</TableCell>
                    <TableCell className="py-2.5 pr-0 text-right text-muted-foreground">{formatBytes(vs.size_bytes)}</TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </CardContent>
        </Card>
      )}

      {/* Folder Breakdown */}
      {folderBreakdown.length > 0 && (
        <Card>
          <CardHeader>
            <CardTitle>Folder breakdown</CardTitle>
          </CardHeader>
          <CardContent>
            <ul className="divide-y divide-border">
              {folderBreakdown.map((fb) => (
                <li key={fb.name} className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1 py-2.5 text-[15px] first:pt-0 last:pb-0">
                  <span className="font-semibold text-foreground">{fb.name}</span>
                  <span className="flex items-center gap-3 text-muted-foreground">
                    <span>{fb.count} items</span>
                    <span>{fb.size_mb.toFixed(1)} MB</span>
                    <Badge variant={PRIORITY_VARIANT[fb.priority] ?? "secondary"} className="capitalize">
                      {fb.priority}
                    </Badge>
                  </span>
                </li>
              ))}
            </ul>
          </CardContent>
        </Card>
      )}

      {/* Fsck Controls */}
      <Card>
        <CardHeader>
          <CardTitle>Filesystem check</CardTitle>
          <CardDescription>Quick = read-only verification · Repair = applies non-interactive fixes</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          {fsckStatus?.running && (
            <Alert>
              <LoaderCircle className="animate-spin" />
              <AlertTitle>Running on {fsckStatus.partition || "…"}</AlertTitle>
              <AlertAction>
                <Button variant="outline" size="sm" onClick={handleCancelFsck} className="text-destructive hover:text-destructive">
                  Cancel
                </Button>
              </AlertAction>
            </Alert>
          )}

          {/* Per-partition controls */}
          <ul className="space-y-2">
            {partitionUsage.map((p) => (
              <li key={p.name} className="flex flex-wrap items-center justify-between gap-3 rounded-xl bg-muted px-3.5 py-2.5">
                <div className="min-w-0 text-[15px]">
                  <span className="font-semibold text-foreground">{p.label || p.name}</span>
                  <span className="ml-2 text-sm text-muted-foreground">{p.name}</span>
                </div>
                <div className="flex gap-2">
                  <Button size="sm" onClick={() => handleStartFsck([p.name], "quick")} disabled={fsckRunning}>
                    Quick Check
                  </Button>
                  <Button variant="outline" size="sm" onClick={() => handleStartFsck([p.name], "repair")} disabled={fsckRunning}>
                    Repair
                  </Button>
                </div>
              </li>
            ))}
          </ul>

          {/* All-partitions controls */}
          <div className="flex flex-wrap gap-2 border-t border-border pt-4">
            <Button onClick={() => handleStartFsck(undefined, "quick")} disabled={fsckRunning}>
              Quick Check (all)
            </Button>
            <Button variant="outline" onClick={() => handleStartFsck(undefined, "repair")} disabled={fsckRunning}>
              Repair (all)
            </Button>
          </div>

          {fsckHistory.length > 0 && (
            <div className="pt-2">
              <h3 className="text-base font-bold text-foreground">History</h3>
              <div className="mt-2 space-y-2">
                {fsckHistory.slice().reverse().slice(0, 10).map((h, i) => {
                  const detail = (h.output || "").trim() || h.error || "";
                  return (
                    <Collapsible key={i} className="group rounded-xl bg-muted text-[15px]">
                      <CollapsibleTrigger className="flex w-full cursor-pointer items-center justify-between gap-3 rounded-xl px-3.5 py-2.5 text-left outline-none focus-visible:ring-3 focus-visible:ring-ring/50">
                        <span className="flex min-w-0 flex-wrap items-center gap-2">
                          <span className="font-semibold text-foreground">{h.partition}</span>
                          {h.fs_type && (
                            <Badge variant="outline" className="uppercase">
                              {h.fs_type}
                            </Badge>
                          )}
                          {h.mode && (
                            <Badge variant="outline" className="uppercase">
                              {h.mode}
                            </Badge>
                          )}
                          <span className="text-sm text-muted-foreground">{formatDate(h.started_at)}</span>
                        </span>
                        <span className="flex shrink-0 items-center gap-2">
                          <span className="text-sm text-muted-foreground">exit {h.exit_code}</span>
                          <Badge variant={FSCK_VARIANT[h.status] ?? "secondary"}>{h.status}</Badge>
                          <ChevronDown className="size-4 text-muted-foreground transition-transform group-data-[state=open]:rotate-180" />
                        </span>
                      </CollapsibleTrigger>
                      <CollapsibleContent className="px-3.5 pb-3">
                        {detail ? (
                          <pre className="max-h-64 overflow-auto rounded-lg bg-card p-3 font-mono text-xs leading-snug break-words whitespace-pre-wrap text-foreground ring-1 ring-border">
                            {detail}
                          </pre>
                        ) : (
                          <p className="text-sm text-muted-foreground italic">No output captured.</p>
                        )}
                      </CollapsibleContent>
                    </Collapsible>
                  );
                })}
              </div>
            </div>
          )}
        </CardContent>
      </Card>
    </div>
  );
}
