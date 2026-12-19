"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import * as api from "@/lib/api";
import type { CleanupPlan, CleanupPolicy, CleanupReport } from "@/lib/types";
import { formatBytes } from "@/lib/format";
import { useToast } from "@/components/Toast";
import { useConfirm } from "@/components/ConfirmDialog";
import { Button } from "@/components/ui/button";
import { CircleAlert, FolderX } from "lucide-react";
import PageHeader from "@/components/PageHeader";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Card, CardAction, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Switch } from "@/components/ui/switch";
import { Badge } from "@/components/ui/badge";

const DEFAULT_KEEP_LAST = 50;

type DraftPolicies = Record<string, CleanupPolicy>;

export default function CleanupPage() {
  const [serverPolicies, setServerPolicies] = useState<DraftPolicies>({});
  const [draft, setDraft] = useState<DraftPolicies>({});
  const [plan, setPlan] = useState<CleanupPlan | null>(null);
  const [lastReport, setLastReport] = useState<CleanupReport | null>(null);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [previewing, setPreviewing] = useState(false);
  const [executing, setExecuting] = useState(false);
  const { showToast } = useToast();
  const confirm = useConfirm();

  const reload = useCallback(() => {
    setLoading(true);
    api
      .getSettings()
      .then((res) => {
        const policies = res.policies || {};
        setServerPolicies(policies);
        setDraft(policies);
      })
      .catch(() => showToast("Failed to load cleanup settings", false))
      .finally(() => setLoading(false));
  }, [showToast]);

  useEffect(() => {
    reload();
  }, [reload]);

  const dirty = useMemo(
    () => JSON.stringify(draft) !== JSON.stringify(serverPolicies),
    [draft, serverPolicies],
  );

  const updatePolicy = (folder: string, updates: Partial<CleanupPolicy>) => {
    setDraft((prev) => ({
      ...prev,
      [folder]: { ...prev[folder], ...updates },
    }));
  };

  const handleSave = async () => {
    setSaving(true);
    try {
      // Clamp invalid keep_last so the server doesn't see 0/NaN.
      const sanitized: DraftPolicies = {};
      for (const [folder, p] of Object.entries(draft)) {
        const keep = Number.isFinite(p.keep_last) && p.keep_last > 0 ? p.keep_last : DEFAULT_KEEP_LAST;
        sanitized[folder] = { ...p, keep_last: keep };
      }
      await api.saveSettings(sanitized);
      setServerPolicies(sanitized);
      setDraft(sanitized);
      setPlan(null);
      showToast("Settings saved");
    } catch (e) {
      showToast(e instanceof Error ? e.message : "Save failed", false);
    } finally {
      setSaving(false);
    }
  };

  const handlePreview = async () => {
    setPreviewing(true);
    setLastReport(null);
    try {
      const res = await api.getPreview();
      setPlan(res.plan);
    } catch (e) {
      showToast(e instanceof Error ? e.message : "Preview failed", false);
    } finally {
      setPreviewing(false);
    }
  };

  const handleExecute = async () => {
    setExecuting(true);
    try {
      // The server recalculates the plan at execute time, so confirm against a
      // plan fetched now — not whatever the Impact card happened to show.
      const { plan: fresh } = await api.getPreview();
      setPlan(fresh);
      if (
        !(await confirm(
          `Delete ${fresh.total_count} events (${formatBytes(fresh.total_size)})? This cannot be undone.`,
          { destructive: true, confirmLabel: "Delete" },
        ))
      ) {
        return;
      }
      const report = await api.executeCleanup(false);
      setLastReport(report);
      setPlan(null);
      showToast(`Cleanup done: ${report.deleted_count} event${report.deleted_count === 1 ? "" : "s"} deleted`);
    } catch (e) {
      showToast(e instanceof Error ? e.message : "Execution failed", false);
    } finally {
      setExecuting(false);
    }
  };

  const header = (
    <PageHeader
      title="Cleanup"
      description="For each folder, keep the most recent N events. Older events are deleted whole (all cameras + metadata together)."
    />
  );

  if (loading) {
    return (
      <div className="w-full space-y-5 p-5 lg:p-8">
        {header}
        <Skeleton className="h-24 rounded-2xl" />
        <Skeleton className="h-24 rounded-2xl" />
        <Skeleton className="h-24 rounded-2xl" />
      </div>
    );
  }

  const folders = Object.keys(draft).sort();

  return (
    <div className="w-full space-y-5 p-5 lg:p-8">
      {header}

      <section className="grid grid-cols-1 items-start gap-3 lg:grid-cols-2">
        {folders.map((folder) => {
          const policy = draft[folder];
          return (
            <Card key={folder}>
              <CardHeader>
                <CardTitle>{folder}</CardTitle>
                <CardAction>
                  <Label className="flex items-center gap-2.5 text-[15px] font-semibold">
                    Enabled
                    <Switch
                      checked={policy.enabled}
                      onCheckedChange={(checked) => updatePolicy(folder, { enabled: checked === true })}
                    />
                  </Label>
                </CardAction>
              </CardHeader>

              {policy.enabled && (
                <CardContent className="space-y-4">
                  <div className="space-y-1.5">
                    <Label htmlFor={`keep-last-${folder}`} className="text-sm font-semibold text-muted-foreground">
                      Keep last N events
                    </Label>
                    <Input
                      id={`keep-last-${folder}`}
                      type="number"
                      min={1}
                      value={policy.keep_last || ""}
                      onChange={(e) => updatePolicy(folder, { keep_last: Number(e.target.value) })}
                      className="w-32"
                    />
                  </div>

                  <Label className="flex items-center gap-2.5 text-[15px] font-medium">
                    <Switch
                      checked={policy.boot_cleanup}
                      onCheckedChange={(checked) => updatePolicy(folder, { boot_cleanup: checked === true })}
                    />
                    Also run automatically on boot
                  </Label>
                </CardContent>
              )}
            </Card>
          );
        })}

        {folders.length === 0 && (
          <Card className="items-center gap-2 px-6 py-10 text-center lg:col-span-2">
            <FolderX className="size-8 text-muted-foreground" />
            <p className="max-w-sm text-[15px] text-muted-foreground">
              No folders detected. Make sure part1 is mounted (Edit mode), then reload.
            </p>
          </Card>
        )}
      </section>

      <div className="flex flex-wrap gap-2">
        <Button onClick={handleSave} disabled={saving || !dirty}>
          {saving ? "Saving..." : dirty ? "Save changes" : "Saved"}
        </Button>
        <Button
          variant="outline"
          onClick={handlePreview}
          disabled={previewing || dirty}
          title={dirty ? "Save changes first" : "Calculate which events would be deleted"}
        >
          {previewing ? "Calculating..." : "Calculate impact"}
        </Button>
        <Button
          variant="destructive"
          onClick={handleExecute}
          disabled={executing || dirty || folders.length === 0}
          title={dirty ? "Save changes first" : "Run cleanup now"}
        >
          {executing ? "Running..." : "Clean now"}
        </Button>
      </div>

      {plan && (
        <Card>
          <CardHeader>
            <CardTitle>Impact</CardTitle>
            <CardAction>
              <Badge variant="warning">Preview</Badge>
            </CardAction>
          </CardHeader>
          <CardContent className="space-y-3">
            <div className="grid grid-cols-2 gap-3">
              <Stat label="Events to delete" value={plan.total_count} />
              <Stat label="Space to free" value={formatBytes(plan.total_size)} />
            </div>

            {Object.entries(plan.breakdown_by_folder).map(([folder, events]) => (
              <div key={folder} className="rounded-xl bg-muted px-3.5 py-3">
                <div className="flex items-center justify-between gap-3">
                  <span className="text-[15px] font-semibold text-foreground">{folder}</span>
                  <span className="text-sm text-muted-foreground">
                    {events.length} event{events.length === 1 ? "" : "s"}
                  </span>
                </div>
                {events.length > 0 && (
                  <p className="mt-1 truncate text-sm text-muted-foreground" title={events.map((e) => e.name).join(", ")}>
                    Oldest: {events[events.length - 1].name} … Newest in deletion: {events[0].name}
                  </p>
                )}
              </div>
            ))}
          </CardContent>
        </Card>
      )}

      {lastReport && (
        <Card>
          <CardHeader>
            <CardTitle>Last cleanup</CardTitle>
          </CardHeader>
          <CardContent className="space-y-3">
            <div className="grid grid-cols-2 gap-3">
              <Stat label="Events deleted" value={lastReport.deleted_count} />
              <Stat label="Space freed" value={formatBytes(lastReport.deleted_size_gb * 1024 * 1024 * 1024)} />
            </div>
            {lastReport.errors && lastReport.errors.length > 0 && (
              <Alert variant="destructive">
                <CircleAlert />
                <AlertTitle>Errors:</AlertTitle>
                <AlertDescription>
                  <ul className="list-disc space-y-0.5 pl-4">
                    {lastReport.errors.map((err, i) => (
                      <li key={i}>{err}</li>
                    ))}
                  </ul>
                </AlertDescription>
              </Alert>
            )}
          </CardContent>
        </Card>
      )}
    </div>
  );
}

function Stat({ label, value }: { label: string; value: React.ReactNode }) {
  return (
    <div className="rounded-xl bg-muted p-3.5">
      <p className="text-sm font-semibold text-muted-foreground">{label}</p>
      <p className="mt-0.5 text-2xl font-extrabold tracking-[-0.01em] text-foreground">{value}</p>
    </div>
  );
}
