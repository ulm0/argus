"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import * as api from "@/lib/api";
import { XIcon } from "lucide-react";
import { Card } from "@/components/ui/card";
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
      className="fixed inset-x-4 bottom-[calc(5.5rem+env(safe-area-inset-bottom))] z-50 flex flex-col gap-2 sm:inset-x-auto sm:right-6 sm:max-w-xs lg:bottom-[max(1.5rem,env(safe-area-inset-bottom))]"
    >
      {alerts.map((alert) => (
        <Card
          key={keyOf(alert)}
          data-section="videos"
          size="sm"
          className="flex-row items-start gap-3 bg-section px-4 text-section-foreground shadow-lg ring-0"
        >
          <span aria-hidden className="mt-1.5 size-2 shrink-0 rounded-full bg-destructive" />
          <Link href="/videos/SentryClips" className="min-w-0">
            <p className="text-[15px] font-bold">New Sentry event</p>
            <p className="mt-0.5 truncate text-sm text-section-muted">{alert.event_name}</p>
            <p className="text-sm text-section-muted">{alert.cameras} camera{alert.cameras !== 1 ? "s" : ""}</p>
          </Link>
          <Button
            variant="ghost"
            size="icon-sm"
            onClick={() => setAlerts((prev) => prev.filter((a) => keyOf(a) !== keyOf(alert)))}
            aria-label="Dismiss"
            className="-my-1.5 -mr-2 ml-auto shrink-0 text-section-foreground hover:bg-card/60"
          >
            <XIcon />
          </Button>
        </Card>
      ))}
    </div>
    {/* Below lg the pill floats just above the bottom tabs, clear of the top
        bar's status pill and of page controls. */}
    {disconnected && (
      <p
        role="status"
        className="fixed left-1/2 bottom-[calc(5.5rem+env(safe-area-inset-bottom))] z-40 flex h-9 -translate-x-1/2 items-center gap-2 rounded-full bg-foreground px-4 text-sm font-medium whitespace-nowrap text-background shadow-lg lg:left-auto lg:right-6 lg:translate-x-0 lg:bottom-[max(1.5rem,env(safe-area-inset-bottom))]"
      >
        <span className="size-1.5 shrink-0 rounded-full bg-warning" aria-hidden />
        <span className="sm:hidden">Alerts reconnecting…</span>
        <span className="hidden sm:inline">Sentry alerts disconnected — retrying</span>
      </p>
    )}
    </>
  );
}
