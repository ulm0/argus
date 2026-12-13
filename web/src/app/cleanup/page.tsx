"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import * as api from "@/lib/api";
import type { CleanupPlan, CleanupPolicy, CleanupReport } from "@/lib/types";
import { formatBytes } from "@/lib/format";
import { useToast } from "@/components/Toast";
import { useConfirm } from "@/components/ConfirmDialog";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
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

  if (loading) {
    return (
      <div className="flex min-h-full items-center justify-center">
        <div className="h-8 w-8 animate-spin rounded-full border-4 border-border border-t-primary" />
      </div>
    );
  }

  const folders = Object.keys(draft).sort();

  return (
    <div className="w-full space-y-6 p-6 lg:p-8">
      <div>
        <h1 className="text-2xl font-bold text-foreground">Cleanup</h1>
        <p className="mt-1 text-sm text-muted-foreground">
          For each folder, keep the most recent N events. Older events are deleted whole (all cameras + metadata together).
        </p>
      </div>

      <section className="space-y-4">
        {folders.map((folder) => {
          const policy = draft[folder];
          return (
            <Card key={folder} className="gap-0 p-6">
              <div className="flex items-center justify-between gap-4">
                <h2 className="text-lg font-semibold text-foreground">{folder}</h2>
                <Label className="flex items-center gap-2 font-normal">
                  <Switch
                    checked={policy.enabled}
                    onCheckedChange={(checked) => updatePolicy(folder, { enabled: checked === true })}
                  />
                  <span className="text-sm text-secondary-foreground">Enabled</span>
                </Label>
              </div>

              {policy.enabled && (
                <div className="mt-4 grid gap-4 sm:grid-cols-2">
                  <div>
                    <Label
                      htmlFor={`keep-last-${folder}`}
                      className="block text-xs font-normal text-muted-foreground"
                    >
                      Keep last N events
                    </Label>
                    <Input
                      id={`keep-last-${folder}`}
                      type="number"
                      min={1}
                      value={policy.keep_last || ""}
                      onChange={(e) =>
                        updatePolicy(folder, { keep_last: Number(e.target.value) })
                      }
                      className="mt-1 block w-32 text-foreground"
                    />
                  </div>

                  <Label className="mt-1 flex items-center gap-2 text-sm font-normal text-secondary-foreground sm:mt-6">
                    <Switch
                      checked={policy.boot_cleanup}
                      onCheckedChange={(checked) => updatePolicy(folder, { boot_cleanup: checked === true })}
                    />
                    Also run automatically on boot
                  </Label>
                </div>
              )}
            </Card>
          );
        })}

        {folders.length === 0 && (
          <Card className="gap-0 p-12 text-center">
            <p className="text-sm text-muted-foreground">
              No folders detected. Make sure part1 is mounted (Edit mode), then reload.
            </p>
          </Card>
        )}
      </section>

      <div className="flex flex-wrap gap-3">
        <Button onClick={handleSave} disabled={saving || !dirty} className="shadow-sm">
          {saving ? "Saving..." : dirty ? "Save changes" : "Saved"}
        </Button>
        <Button
          variant="outline"
          onClick={handlePreview}
          disabled={previewing || dirty}
          title={dirty ? "Save changes first" : "Calculate which events would be deleted"}
          className="text-secondary-foreground"
        >
          {previewing ? "Calculating..." : "Calculate impact"}
        </Button>
        <Button
          variant="destructive"
          onClick={handleExecute}
          disabled={executing || dirty || folders.length === 0}
          title={dirty ? "Save changes first" : "Run cleanup now"}
          className="shadow-sm"
        >
          {executing ? "Running..." : "Clean now"}
        </Button>
      </div>

      {plan && (
        <Card className="gap-0 p-6">
          <div className="flex items-center justify-between">
            <h2 className="text-lg font-semibold text-foreground">Impact</h2>
            <Badge className="h-auto rounded bg-warning/12 px-2.5 py-0.5 text-warning">
              Preview
            </Badge>
          </div>
          <div className="mt-4 grid grid-cols-2 gap-4">
            <div className="rounded-sm bg-muted p-3">
              <span className="text-xs text-muted-foreground">Events to delete</span>
              <p className="text-xl font-bold text-foreground">{plan.total_count}</p>
            </div>
            <div className="rounded-sm bg-muted p-3">
              <span className="text-xs text-muted-foreground">Space to free</span>
              <p className="text-xl font-bold text-foreground">{formatBytes(plan.total_size)}</p>
            </div>
          </div>

          {Object.entries(plan.breakdown_by_folder).length > 0 && (
            <div className="mt-4 space-y-3">
              {Object.entries(plan.breakdown_by_folder).map(([folder, events]) => (
                <div key={folder} className="rounded-sm bg-muted p-3">
                  <div className="flex items-center justify-between">
                    <span className="text-sm font-semibold text-foreground">{folder}</span>
                    <span className="text-xs text-muted-foreground">
                      {events.length} event{events.length === 1 ? "" : "s"}
                    </span>
                  </div>
                  {events.length > 0 && (
                    <p className="mt-1 truncate text-xs text-muted-foreground" title={events.map((e) => e.name).join(", ")}>
                      Oldest: {events[events.length - 1].name} … Newest in deletion: {events[0].name}
                    </p>
                  )}
                </div>
              ))}
            </div>
          )}
        </Card>
      )}

      {lastReport && (
        <Card className="gap-0 p-6">
          <h2 className="text-lg font-semibold text-foreground">Last cleanup</h2>
          <div className="mt-4 grid grid-cols-2 gap-4">
            <div className="rounded-sm bg-muted p-3">
              <span className="text-xs text-muted-foreground">Events deleted</span>
              <p className="text-xl font-bold text-foreground">{lastReport.deleted_count}</p>
            </div>
            <div className="rounded-sm bg-muted p-3">
              <span className="text-xs text-muted-foreground">Space freed</span>
              <p className="text-xl font-bold text-foreground">
                {formatBytes(lastReport.deleted_size_gb * 1024 * 1024 * 1024)}
              </p>
            </div>
          </div>
          {lastReport.errors && lastReport.errors.length > 0 && (
            <div className="mt-4">
              <p className="text-xs font-semibold text-destructive">Errors:</p>
              <ul className="mt-1 space-y-0.5">
                {lastReport.errors.map((err, i) => (
                  <li key={i} className="text-xs text-destructive">{err}</li>
                ))}
              </ul>
            </div>
          )}
        </Card>
      )}
    </div>
  );
}
