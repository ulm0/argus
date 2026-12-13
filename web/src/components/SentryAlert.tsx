"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import * as api from "@/lib/api";
import { XIcon } from "lucide-react";
import { Button } from "@/components/ui/button";

interface SentryEvent {
  event_name: string;
  timestamp: string;
  cameras: number;
}

const keyOf = (e: SentryEvent) => `${e.timestamp}-${e.event_name}`;

export default function SentryAlert() {
  const [alerts, setAlerts] = useState<SentryEvent[]>([]);
  const [disconnected, setDisconnected] = useState(false);

  useEffect(() => {
    const evtSource = new EventSource(api.sentryEventsURL());

    evtSource.onopen = () => setDisconnected(false);
    evtSource.onerror = () => setDisconnected(true);

    evtSource.onmessage = (e) => {
      try {
        const event = JSON.parse(e.data) as SentryEvent;
        // Sentry alerts never auto-dismiss: this is the incident-response moment
        // and the phone is usually locked when the event fires.
        setAlerts((prev) =>
          prev.some((a) => keyOf(a) === keyOf(event)) ? prev : [...prev, event],
        );
      } catch {}
    };

    return () => evtSource.close();
  }, []);

  if (alerts.length === 0 && !disconnected) return null;

  return (
    <>
    <div
      role="alert"
      className="fixed bottom-[max(1.5rem,env(safe-area-inset-bottom))] right-6 z-50 flex max-w-xs flex-col gap-2"
    >
      {alerts.map((alert) => (
        <div
          key={keyOf(alert)}
          className="flex items-start gap-3 rounded-lg bg-card border border-border px-4 py-3 shadow-lg"
        >
          <div className="mt-0.5 h-2 w-2 shrink-0 rounded-full bg-destructive" />
          <Link href="/videos/SentryClips" className="min-w-0">
            <p className="text-sm font-semibold text-foreground">New Sentry Event</p>
            <p className="mt-0.5 text-xs text-muted-foreground truncate">{alert.event_name}</p>
            <p className="text-xs text-muted-foreground">{alert.cameras} camera{alert.cameras !== 1 ? "s" : ""}</p>
          </Link>
          <Button
            variant="ghost"
            size="icon-sm"
            onClick={() => setAlerts((prev) => prev.filter((a) => keyOf(a) !== keyOf(alert)))}
            aria-label="Dismiss"
            className="-my-1.5 -mr-2 ml-auto shrink-0 text-muted-foreground hover:text-foreground"
          >
            <XIcon />
          </Button>
        </div>
      ))}
    </div>
    {/* Below lg the pill sits in the empty top bar beside the hamburger, so a
        flaky link never parks it over page controls. */}
    {disconnected && (
      <p
        role="status"
        className="fixed right-4 top-4 z-50 flex h-10 items-center gap-2 rounded bg-card px-3 text-xs text-muted-foreground shadow-lg ring-1 ring-border lg:top-auto lg:right-6 lg:bottom-[max(1.5rem,env(safe-area-inset-bottom))]"
      >
        <span className="size-1.5 shrink-0 rounded-full bg-warning" aria-hidden />
        <span className="sm:hidden">Alerts reconnecting…</span>
        <span className="hidden sm:inline">Sentry alerts disconnected — retrying</span>
      </p>
    )}
    </>
  );
}
