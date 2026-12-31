"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import Link from "next/link";
import dynamic from "next/dynamic";
import { usePathname } from "next/navigation";
import { Menu, Moon, Sun } from "lucide-react";
import { useTheme } from "@/components/ThemeProvider";
import SystemPanel from "@/components/SystemPanel";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { getStatus, getUpdateStatus } from "@/lib/api";
import { NAV_ITEMS, isActive, sectionFor, type NavItem } from "@/lib/sections";
import { cn } from "@/lib/utils";
import type { AppStatus } from "@/lib/types";

// Both sheets are fetched the first time they are wanted, so Radix's dialog
// code stays off every page's first download.
const MobileNavDrawer = dynamic(() => import("./MobileNavDrawer"), { ssr: false });
const StatusSheet = dynamic(() => import("./StatusSheet"), { ssr: false });

/** What was on the last time, for the menu before the first answer. */
const FEATURES_KEY = "argus-features";

function ArgusMark({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 24 24" aria-hidden className={className}>
      <path
        d="M2.5 12S6 5.5 12 5.5 21.5 12 21.5 12 18 18.5 12 18.5 2.5 12 2.5 12z"
        fill="none"
        stroke="currentColor"
        strokeWidth={2}
        strokeLinejoin="round"
      />
      <circle cx={12} cy={12} r={3.25} fill="currentColor" />
    </svg>
  );
}

/** The status pill: the one thing an owner checks before walking away. */
function ModePill({
  status,
  onClick,
  onPointerDown,
  pillRef,
}: {
  status: AppStatus | null;
  onClick: () => void;
  onPointerDown: () => void;
  pillRef: React.Ref<HTMLButtonElement>;
}) {
  const mode = status?.mode ?? "unknown";
  return (
    <Button
      ref={pillRef}
      variant="default"
      size="sm"
      onClick={onClick}
      onPointerDown={onPointerDown}
      aria-label={`Device status: ${status?.mode_label ?? "unknown"}. Open device controls`}
      className="rounded-full bg-foreground px-3.5 text-background hover:bg-foreground/85"
    >
      <span
        aria-hidden
        className={cn(
          "size-2 rounded-full",
          mode === "present" ? "bg-success" : mode === "edit" ? "bg-warning" : "bg-muted-foreground",
        )}
      />
      {status?.mode_label ?? "Device"}
    </Button>
  );
}

export default function AppShell({ children }: { children: React.ReactNode }) {
  const pathname = usePathname() ?? "/";
  const section = sectionFor(pathname);
  const { resolvedTheme, setTheme } = useTheme();
  const [status, setStatus] = useState<AppStatus | null>(null);
  const [lastFeatures, setLastFeatures] = useState<AppStatus["features"] | null>(null);
  const [menuOpen, setMenuOpen] = useState(false);
  const [menuWanted, setMenuWanted] = useState(false);
  const [statusOpen, setStatusOpen] = useState(false);
  const [statusWanted, setStatusWanted] = useState(false);
  const [currentVersion, setCurrentVersion] = useState("dev");
  const [latestVersion, setLatestVersion] = useState<string | null>(null);
  const [updateAvailable, setUpdateAvailable] = useState(false);
  const menuButtonRef = useRef<HTMLButtonElement>(null);
  const pillRef = useRef<HTMLButtonElement>(null);

  // The drawer only exists below lg; growing past it would otherwise leave its
  // scrim covering the desktop layout.
  useEffect(() => {
    const mq = window.matchMedia("(min-width: 1024px)");
    const close = () => {
      if (mq.matches) {
        setMenuOpen(false);
        setStatusOpen(false);
      }
    };
    mq.addEventListener("change", close);
    return () => mq.removeEventListener("change", close);
  }, []);

  useEffect(() => {
    try {
      setLastFeatures(JSON.parse(localStorage.getItem(FEATURES_KEY) ?? "null"));
    } catch {} // private browsing, or not JSON
  }, []);

  // The pill reports the mode, so it refreshes on a slow cadence and whenever
  // the status sheet closes (the user may just have switched it).
  useEffect(() => {
    if (statusOpen) return;
    let cancelled = false;
    const load = () => {
      if (document.hidden) return;
      getStatus()
        .then((s) => {
          if (cancelled) return;
          setStatus(s);
          try {
            localStorage.setItem(FEATURES_KEY, JSON.stringify(s.features));
          } catch {} // private browsing
        })
        .catch(() => {});
    };
    load();
    const id = setInterval(load, 30_000);
    document.addEventListener("visibilitychange", load);
    return () => {
      cancelled = true;
      clearInterval(id);
      document.removeEventListener("visibilitychange", load);
    };
  }, [statusOpen]);

  useEffect(() => {
    let cancelled = false;
    getUpdateStatus()
      .then((u) => {
        if (cancelled) return;
        setCurrentVersion(u.current || "dev");
        setLatestVersion(u.latest ?? null);
        setUpdateAvailable(Boolean(u.update_available));
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  }, []);

  // Browser chrome takes the section tint so the top bar runs into it.
  useEffect(() => {
    const color = getComputedStyle(document.documentElement.querySelector("[data-app-shell]") ?? document.body)
      .getPropertyValue("--section")
      .trim();
    if (!color) return;
    document.querySelectorAll('meta[name="theme-color"]').forEach((m) => m.setAttribute("content", color));
  }, [section, resolvedTheme]);

  const toggleTheme = useCallback(() => {
    setTheme(resolvedTheme === "dark" ? "light" : "dark");
  }, [resolvedTheme, setTheme]);

  // Only what is on is in the menu. Until the status arrives it is as it was last time, so nothing shifts under a tap on
  // a slow Pi.
  const features = status?.features ?? lastFeatures;
  const navItems = NAV_ITEMS.filter((item: NavItem) => !item.featureKey || !features || features[item.featureKey]);

  const hasUpdate = updateAvailable && latestVersion && latestVersion !== currentVersion;

  const navList = (
    <nav aria-label="Main" className="flex flex-col gap-1">
      {navItems.map((item) => {
        const active = isActive(pathname, item.href);
        const Icon = item.icon;
        return (
          <Button
            key={item.href}
            asChild
            variant="ghost"
            className={cn(
              "h-12 justify-start gap-3 rounded-xl px-2 text-base font-semibold text-foreground",
              active && "bg-section text-section-foreground hover:bg-section",
            )}
          >
            <Link
              href={item.href}
              data-section={item.section}
              aria-current={active ? "page" : undefined}
              onClick={() => setMenuOpen(false)}
            >
              <span
                className={cn(
                  "flex size-8 items-center justify-center rounded-lg bg-section text-section-foreground",
                  active && "bg-card/70",
                )}
              >
                <Icon className="size-[18px]" strokeWidth={2} />
              </span>
              {item.label}
            </Link>
          </Button>
        );
      })}
    </nav>
  );

  const navFooter = (
    <div className="flex flex-col gap-3 border-t border-border pt-4">
      <Button variant="ghost" onClick={toggleTheme} className="h-12 justify-start gap-3 px-2 text-base">
        <span className="flex size-8 items-center justify-center rounded-lg bg-muted">
          {resolvedTheme === "dark" ? <Sun className="size-[18px]" /> : <Moon className="size-[18px]" />}
        </span>
        {resolvedTheme === "dark" ? "Light theme" : "Dark theme"}
      </Button>
      <div className="flex flex-wrap items-center gap-2 px-2">
        <Badge variant="secondary">Argus {currentVersion}</Badge>
        {hasUpdate && <Badge>Update {latestVersion} available</Badge>}
      </div>
    </div>
  );

  const wordmark = (
    <Link href="/" className="flex items-center gap-2 rounded-lg text-xl font-extrabold tracking-[-0.01em]">
      <ArgusMark className="size-6" />
      Argus
    </Link>
  );

  return (
    <div data-app-shell data-section={section} className="flex h-dvh w-full overflow-hidden">
      {/* Desktop sidebar */}
      <aside className="hidden w-(--sidebar-width) shrink-0 flex-col gap-6 overflow-y-auto border-r border-border bg-card p-4 lg:flex">
        <div className="flex items-center justify-between gap-2 px-2 pt-2">
          {wordmark}
        </div>
        {navList}
        <div className="mt-auto">{navFooter}</div>
      </aside>

      <div className="flex min-w-0 flex-1 flex-col">
        {/* Phone top bar: section tint, runs straight into the page band */}
        <header className="flex h-14 shrink-0 items-center gap-1 bg-section pr-3 pl-1 text-section-foreground lg:hidden">
          <Button
            ref={menuButtonRef}
            variant="ghost"
            size="icon-lg"
            className="hover:bg-foreground/8"
            aria-label="Open menu"
            aria-expanded={menuOpen}
            onPointerDown={() => setMenuWanted(true)}
            onClick={() => {
              setMenuWanted(true);
              setMenuOpen(true);
            }}
          >
            <Menu className="size-6" />
          </Button>
          {wordmark}
          <div className="ml-auto">
            <ModePill
              status={status}
              pillRef={pillRef}
              onPointerDown={() => setStatusWanted(true)}
              onClick={() => {
                setStatusWanted(true);
                setStatusOpen(true);
              }}
            />
          </div>
        </header>

        <main className="min-h-0 flex-1 overflow-y-auto bg-background">{children}</main>

        {/* Phone bottom tabs: the bar wears the current section's tint; the active tab lifts onto a card */}
        <nav
          aria-label="Sections"
          className="flex shrink-0 items-end gap-1 bg-section px-2 pt-2 pb-[max(0.5rem,env(safe-area-inset-bottom))] lg:hidden"
        >
          {navItems.filter((n) => n.tab).map((item) => {
            const active = isActive(pathname, item.href);
            const Icon = item.icon;
            return (
              <Button
                key={item.href}
                asChild
                variant="ghost"
                className={cn(
                  "h-14 min-w-0 flex-1 flex-col gap-0.5 rounded-xl bg-card px-1 text-[13px] font-semibold text-primary hover:bg-card hover:text-primary",
                  !active && "h-12 bg-transparent text-section-muted hover:bg-card/60 hover:text-section-foreground",
                )}
              >
                <Link
                  href={item.href}
                  data-section={item.section}
                  aria-current={active ? "page" : undefined}
                >
                  <Icon className="size-5" strokeWidth={active ? 2.4 : 2} />
                  <span className="truncate">{item.short ?? item.label}</span>
                </Link>
              </Button>
            );
          })}
        </nav>
      </div>

      <SystemPanel />

      {menuWanted && (
        <MobileNavDrawer open={menuOpen} onOpenChange={setMenuOpen} returnFocusTo={menuButtonRef}>
          <div className="flex h-full flex-col gap-6 overflow-y-auto p-4">
            <div className="px-2 pt-2">{wordmark}</div>
            {navList}
            <div className="mt-auto">{navFooter}</div>
          </div>
        </MobileNavDrawer>
      )}
      {statusWanted && (
        <StatusSheet open={statusOpen} onOpenChange={setStatusOpen} returnFocusTo={pillRef} />
      )}
    </div>
  );
}
