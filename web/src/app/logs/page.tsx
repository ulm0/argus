"use client";

import { useEffect, useRef, useState, useCallback } from "react";
import * as api from "@/lib/api";
import type { LogLine, LogPriority } from "@/lib/types";
import { useToast } from "@/components/Toast";
import { ArrowDown, Copy, Download, Eraser, RefreshCw } from "lucide-react";
import PageHeader from "@/components/PageHeader";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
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

const PRIORITY_BADGE: Record<LogPriority, "destructive" | "warning" | "secondary" | "outline"> = {
  error: "destructive",
  warn:  "warning",
  info:  "secondary",
  debug: "outline",
};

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
  const [units, setUnits] = useState(["argus", "kernel"]); // on every system; the server knows the others
  const [follow, setFollow] = useState(true);
  const { showToast } = useToast();

  const esRef = useRef<EventSource | null>(null);
  const containerRef = useRef<HTMLDivElement>(null);
  const bufferRef = useRef<KeyedLine[]>([]);
  const idRef = useRef(0);
  const rafRef = useRef<number | null>(null);
  const replayLeftRef = useRef(0);

  useEffect(() => {
    api.getLogUnits().then((r) => setUnits(r.units)).catch(() => {});
  }, []);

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
    // Scroll the viewer itself: scrollIntoView would also scroll the page that
    // now holds the viewer below its header.
    const el = containerRef.current;
    if (autoScroll && el) el.scrollTop = el.scrollHeight;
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
    <div className="w-full space-y-5 p-5 lg:p-8">
      <PageHeader
        title="Logs"
        description="What Argus and the system write to their logs, live."
        actions={
          <Badge variant={connected ? "success" : "secondary"} className="bg-card/70">
            <span aria-hidden className="size-1.5 rounded-full bg-current" />
            {connected ? "Connected" : "Disconnected"}
          </Badge>
        }
      />

      {/* Controls */}
      <div className="grid grid-cols-2 gap-2 sm:flex sm:flex-wrap sm:items-center">
        {/* Unit selector */}
        <Select value={unit} onValueChange={setUnit}>
          <SelectTrigger aria-label="Log" className="w-full sm:w-44">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {units.map((u) => (
              <SelectItem key={u} value={u}>
                {u}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>

        {/* Priority filter */}
        <Select value={filter} onValueChange={(v) => setFilter(v as LogPriority | "all")}>
          <SelectTrigger aria-label="Priority filter" className="w-full sm:w-40">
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
          className="col-span-2 sm:w-56"
        />

        {/* Follow toggle */}
        <Label className="col-span-2 flex h-10 items-center gap-2.5 text-[15px] font-semibold sm:col-span-1 sm:px-1">
          <Switch checked={follow} onCheckedChange={(checked) => setFollow(checked === true)} />
          Follow
        </Label>
      </div>

      <div className="flex flex-wrap items-center gap-2">
        {/* Reconnect */}
        <Button variant="outline" size="sm" onClick={connect}>
          <RefreshCw />
          Reconnect
        </Button>

        {/* Export */}
        <Button variant="outline" size="sm" onClick={downloadLines} disabled={visible.length === 0}>
          <Download />
          Download
        </Button>

        <Button variant="outline" size="sm" onClick={copyLines} disabled={visible.length === 0}>
          <Copy />
          Copy
        </Button>

        {/* Clear */}
        <Button variant="outline" size="sm" onClick={clearLines} className="text-destructive hover:text-destructive">
          <Eraser />
          Clear
        </Button>

        <span className="ml-auto text-sm font-medium text-muted-foreground">
          {visible.length}/{lines.length} lines
        </span>
      </div>

      {/* Log viewer */}
      <Card className="relative gap-0 py-0">
        <div
          ref={containerRef}
          onScroll={handleScroll}
          className="h-[62dvh] min-h-72 overflow-y-auto font-mono text-xs lg:h-[calc(100dvh-24rem)]"
        >
          {visible.length === 0 ? (
            <div className="flex h-32 items-center justify-center font-sans text-[15px] text-muted-foreground">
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
                    className="border-border/60 hover:bg-muted/50"
                  >
                    <TableCell className="w-[80px] px-3 py-1.5 align-top text-muted-foreground sm:w-[180px]">
                      <span className="hidden sm:inline">{date} </span>
                      {time}
                    </TableCell>
                    <TableCell className="w-16 px-1 py-1.5 align-top">
                      <Badge
                        variant={PRIORITY_BADGE[line.priority]}
                        className="h-5 rounded-md px-1.5 font-sans text-[11px] uppercase tracking-wide"
                      >
                        {line.priority}
                      </Badge>
                    </TableCell>
                    <TableCell
                      className={cn("px-3 py-1.5 break-all whitespace-normal", PRIORITY_STYLES[line.priority])}
                    >
                      {line.message}
                    </TableCell>
                  </TableRow>
                  );
                })}
              </TableBody>
            </Table>
          )}
        </div>

        {/* Auto-scroll hint */}
        {!autoScroll && (
          <Button
            size="sm"
            onClick={() => {
              setAutoScroll(true);
              containerRef.current?.scrollTo({ top: containerRef.current.scrollHeight, behavior: "smooth" });
            }}
            className="absolute right-3 bottom-3"
          >
            <ArrowDown />
            Scroll to bottom
          </Button>
        )}
      </Card>
    </div>
  );
}
