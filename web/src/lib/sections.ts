import {
  Bell,
  BrushCleaning,
  ChartColumn,
  House,
  Music,
  Paintbrush,
  ScrollText,
  Settings,
  Sparkles,
  Video,
  type LucideIcon,
} from "lucide-react";
import type { AppStatus } from "@/lib/types";

/** The tint a page wears. Each maps to a `--tint-*` token in globals.css. */
export type Section =
  | "home"
  | "videos"
  | "chimes"
  | "shows"
  | "music"
  | "wraps"
  | "analytics"
  | "cleanup"
  | "system";

export interface NavItem {
  href: string;
  label: string;
  /** Shorter label for the bottom tab bar. */
  short?: string;
  section: Section;
  icon: LucideIcon;
  featureKey?: keyof AppStatus["features"];
  /** Shown in the phone's bottom tab bar; the rest live in the menu. */
  tab?: boolean;
}

export const NAV_ITEMS: NavItem[] = [
  { href: "/", label: "Home", section: "home", icon: House, tab: true },
  { href: "/videos", label: "Videos", section: "videos", icon: Video, featureKey: "videos_available", tab: true },
  { href: "/chimes", label: "Chimes", section: "chimes", icon: Bell, featureKey: "chimes_available", tab: true },
  { href: "/lightshows", label: "Light shows", short: "Shows", section: "shows", icon: Sparkles, featureKey: "shows_available", tab: true },
  { href: "/music", label: "Music", section: "music", icon: Music, featureKey: "music_available", tab: true },
  { href: "/wraps", label: "Wraps", section: "wraps", icon: Paintbrush, featureKey: "wraps_available" },
  { href: "/analytics", label: "Analytics", section: "analytics", icon: ChartColumn, featureKey: "analytics_available" },
  { href: "/cleanup", label: "Cleanup", section: "cleanup", icon: BrushCleaning },
  { href: "/logs", label: "Logs", section: "system", icon: ScrollText },
  { href: "/settings", label: "Settings", section: "system", icon: Settings },
];

export function isActive(pathname: string, href: string): boolean {
  if (href === "/") return pathname === "/";
  return pathname === href || pathname.startsWith(`${href}/`);
}

export function sectionFor(pathname: string): Section {
  return NAV_ITEMS.find((n) => n.href !== "/" && isActive(pathname, n.href))?.section ?? "home";
}
