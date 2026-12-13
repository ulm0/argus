"use client";

import { useEffect, useRef, useState, useCallback } from "react";
import * as api from "@/lib/api";
import type { LogLine, LogPriority } from "@/lib/types";
import { useToast } from "@/components/Toast";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Switch } from "@/components/ui/switch";
import { Badge } from "@/components/ui/badge";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Table, TableBody, TableCell, TableRow } from "@/components/ui/table";
import { cn } from "@/lib/utils";

const MAX_LINES = 1000;
// How many historical lines the server dumps on every (re)connect.
const BACKLOG_LINES = 200;

type KeyedLine = LogLine & { id: number };

// Journal entries carry no id, so identity is the whole line. Second-resolution
// timestamps mean two identical messages in the same second collapse, which is
// why this is only applied to the replayed backlog and not the live tail.
const lineKey = (l: LogLine) => `${l.timestamp}|${l.priority}|${l.message}`;

const PRIORITY_STYLES: Record<LogPriority, string> = {
  error: "text-destructive",
  warn:  "text-warning",
  info:  "text-foreground",
  debug: "text-muted-foreground",
};

const PRIORITY_BADGE: Record<LogPriority, string> = {
  error: "bg-destructive/12 text-destructive",
  warn:  "bg-warning/12 text-warning",
  info:  "bg-primary/10 text-link",
  debug: "bg-muted text-muted-foreground",
};

const UNITS = ["argus", "NetworkManager", "hostapd", "smbd", "sshd", "kernel"];

// Journal timestamps arrive as 2006-01-02T15:04:05-0700. On a phone only the
// clock time fits next to the message, so the date is split off and hidden.
function splitTimestamp(ts: string): [string, string] {
  const t = ts.indexOf("T");
  return t < 0 ? ["", ts] : [ts.slice(0, t), ts.slice(t + 1, t + 9)];
}

export default function LogsPage() {
  const [lines, setLines] = useState<KeyedLine[]>([]);
  const [connected, setConnected] = useState(false);
  const [autoScroll, setAutoScroll] = useState(true);
  const [filter, setFilter] = useState<LogPriority | "all">("all");
  const [search, setSearch] = useState("");
  const [unit, setUnit] = useState("argus");
  const [follow, setFollow] = useState(true);
  const { showToast } = useToast();

  const bottomRef = useRef<HTMLDivElement>(null);
  const esRef = useRef<EventSource | null>(null);
  const containerRef = useRef<HTMLDivElement>(null);
  const bufferRef = useRef<KeyedLine[]>([]);
  const idRef = useRef(0);
  const rafRef = useRef<number | null>(null);
  const replayLeftRef = useRef(0);

  const connect = useCallback(() => {
    if (esRef.current) {
      esRef.current.close();
      esRef.current = null;
    }
    if (rafRef.current !== null) {
      cancelAnimationFrame(rafRef.current);
      rafRef.current = null;
    }
    bufferRef.current = [];
    setLines([]);
    setConnected(false);

    const es = api.openLogsStream({ unit, n: 200, follow });
    esRef.current = es;

    es.onopen = () => {
      setConnected(true);
      // EventSource silently auto-reconnects after an AP blip and the server
      // replays its recent history every time. Clearing here would wipe what the
      // user is reading, so keep the lines and drop the replayed duplicates
      // instead — only for the length of that replay.
      replayLeftRef.current = BACKLOG_LINES;
    };

    // Coalesce bursts (200-line replay + follow tail) into one render per frame.
    const flush = () => {
      rafRef.current = null;
      const incoming = bufferRef.current;
      if (incoming.length === 0) return;
      bufferRef.current = [];
      // Only the first flush after a reconnect can contain the replayed backlog,
      // so disarm on that flush rather than counting lines down from 200 — a unit
      // with a shorter journal would otherwise keep filtering genuinely new lines.
      const dedupe = replayLeftRef.current > 0;
      if (dedupe) replayLeftRef.current = 0;
      setLines((prev) => {
        let add = incoming;
        if (dedupe) {
          const seen = new Set(prev.map(lineKey));
          add = incoming.filter((l) => !seen.has(lineKey(l)));
        }
        const next = prev.concat(add);
        return next.length > MAX_LINES ? next.slice(next.length - MAX_LINES) : next;
      });
    };

    es.onmessage = (e) => {
      try {
        const line = JSON.parse(e.data) as LogLine;
        bufferRef.current.push({ ...line, id: idRef.current++ });
        if (rafRef.current === null) {
          rafRef.current = requestAnimationFrame(flush);
        }
      } catch {
        // skip malformed lines
      }
    };

    es.onerror = () => {
      setConnected(false);
      // In follow mode keep the stream so EventSource auto-reconnects after a
      // transient drop; only close when the server ends the initial dump.
      if (!follow) es.close();
    };
  }, [unit, follow]);

  useEffect(() => {
    connect();
    return () => {
      esRef.current?.close();
      if (rafRef.current !== null) {
        cancelAnimationFrame(rafRef.current);
        rafRef.current = null;
      }
    };
  }, [connect]);

  useEffect(() => {
    if (autoScroll && bottomRef.current) {
      bottomRef.current.scrollIntoView({ behavior: "auto" });
    }
  }, [lines, autoScroll]);

  const handleScroll = useCallback(() => {
    const el = containerRef.current;
    if (!el) return;
    const atBottom = el.scrollHeight - el.scrollTop - el.clientHeight < 60;
    setAutoScroll(atBottom);
  }, []);

  const clearLines = () => setLines([]);

  const visible = lines.filter((l) => {
    if (filter !== "all" && l.priority !== filter) return false;
    if (search && !l.message.toLowerCase().includes(search.toLowerCase())) return false;
    return true;
  });

  // Export what is on screen, not the whole buffer: the filters are how the
  // user narrowed down the incident they want to hand over. Serialised from
  // memory, so exporting costs the Pi nothing.
  const serialize = () =>
    visible.map((l) => `${l.timestamp} ${l.priority.toUpperCase()} ${l.message}`).join("\n");

  const downloadLines = () => {
    const url = URL.createObjectURL(new Blob([serialize()], { type: "text/plain" }));
    const a = document.createElement("a");
    a.href = url;
    a.download = `argus-${unit}-${new Date().toISOString().slice(0, 10)}.log`;
    // Some browsers cancel the download if the anchor is detached or the blob URL
    // is revoked before they have started reading it.
    document.body.appendChild(a);
    a.click();
    a.remove();
    setTimeout(() => URL.revokeObjectURL(url), 0);
  };

  const copyLines = async () => {
    try {
      await navigator.clipboard.writeText(serialize());
      showToast(`${visible.length} line${visible.length === 1 ? "" : "s"} copied`);
    } catch {
      showToast("Copy failed — clipboard unavailable", false);
    }
  };

  return (
    <div className="flex h-full flex-col p-6 gap-4">
      <div>
        <h1 className="text-2xl font-bold text-foreground">Journal Logs</h1>
        <p className="mt-1 text-sm text-muted-foreground">
          Live stream of systemd journal entries.
        </p>
      </div>

      {/* Controls */}
      <div className="flex flex-wrap items-center gap-3">
        {/* Unit selector */}
        <Select value={unit} onValueChange={setUnit}>
          <SelectTrigger
            aria-label="Systemd unit"
            className="bg-muted text-foreground data-[size=default]:h-9 dark:bg-muted"
          >
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {UNITS.map((u) => (
              <SelectItem key={u} value={u}>
                {u}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>

        {/* Priority filter */}
        <Select value={filter} onValueChange={(v) => setFilter(v as LogPriority | "all")}>
          <SelectTrigger
            aria-label="Priority filter"
            className="bg-muted text-foreground data-[size=default]:h-9 dark:bg-muted"
          >
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="all">All levels</SelectItem>
            <SelectItem value="error">Error</SelectItem>
            <SelectItem value="warn">Warning</SelectItem>
            <SelectItem value="info">Info</SelectItem>
            <SelectItem value="debug">Debug</SelectItem>
          </SelectContent>
        </Select>

        {/* Search */}
        <Input
          type="search"
          aria-label="Search log messages"
          placeholder="Filter messages…"
          value={search}
          onChange={(e) => setSearch(e.target.value)}
          className="h-9 w-52 bg-muted text-foreground dark:bg-muted"
        />

        {/* Follow toggle */}
        <Label className="flex items-center gap-2 text-sm font-normal text-secondary-foreground">
          <Switch checked={follow} onCheckedChange={(checked) => setFollow(checked === true)} />
          Follow
        </Label>

        {/* Reconnect */}
        <Button variant="secondary" onClick={connect}>
          Reconnect
        </Button>

        {/* Export */}
        <Button variant="secondary" onClick={downloadLines} disabled={visible.length === 0}>
          Download
        </Button>

        <Button variant="secondary" onClick={copyLines} disabled={visible.length === 0}>
          Copy
        </Button>

        {/* Clear */}
        <Button
          variant="secondary"
          onClick={clearLines}
          className="hover:border-destructive/50 hover:text-destructive"
        >
          Clear
        </Button>

        {/* Status indicator */}
        <div className="ml-auto flex items-center gap-2 text-xs text-muted-foreground">
          <span
            className={`h-2 w-2 rounded-full ${connected ? "bg-emerald-400" : "bg-muted-foreground"}`}
          />
          {connected ? "Connected" : "Disconnected"}
          <span className="ml-2">
            {visible.length}/{lines.length} lines
          </span>
        </div>
      </div>

      {/* Log viewer */}
      <div
        ref={containerRef}
        onScroll={handleScroll}
        className="flex-1 overflow-y-auto rounded bg-card shadow-sm font-mono text-xs"
        style={{ minHeight: 0 }}
      >
        {visible.length === 0 ? (
          <div className="flex h-32 items-center justify-center text-muted-foreground">
            {connected ? "Waiting for log entries…" : "Not connected."}
          </div>
        ) : (
          <Table className="border-collapse text-xs">
            <TableBody>
              {visible.map((line) => {
                const [date, time] = splitTimestamp(line.timestamp);
                return (
                <TableRow
                  key={line.id}
                  className="border-border/30"
                >
                  <TableCell className="w-[80px] px-3 py-1 text-muted-foreground sm:w-[180px]">
                    <span className="hidden sm:inline">{date} </span>
                    {time}
                  </TableCell>
                  <TableCell className="w-14 px-2 py-1">
                    <Badge
                      className={cn(
                        "h-auto rounded border-0 px-1 py-0.5 text-[11px] font-semibold uppercase tracking-wide",
                        PRIORITY_BADGE[line.priority],
                      )}
                    >
                      {line.priority}
                    </Badge>
                  </TableCell>
                  <TableCell
                    className={cn("px-3 py-1 break-all whitespace-normal", PRIORITY_STYLES[line.priority])}
                  >
                    {line.message}
                  </TableCell>
                </TableRow>
                );
              })}
            </TableBody>
          </Table>
        )}
        <div ref={bottomRef} />
      </div>

      {/* Auto-scroll hint */}
      {!autoScroll && (
        <Button
          onClick={() => {
            setAutoScroll(true);
            bottomRef.current?.scrollIntoView({ behavior: "smooth" });
          }}
          className="self-end shadow-lg"
        >
          ↓ Scroll to bottom
        </Button>
      )}
    </div>
  );
}
