---
name: Argus
description: Your car's footage, on your Pi, in your pocket.
colors:
  signal-blue: "#005aff"
  signal-blue-hover: "#2e78ff"
  signal-blue-dark: "#1a66f5"
  signal-blue-text-dark: "#a8c3f4"
  paper: "#ffffff"
  paper-recessed: "#fafafa"
  paper-well: "#f0f0f0"
  graphite: "#171717"
  graphite-recessed: "#1a1a1a"
  graphite-card: "#242424"
  graphite-well: "#2a2a2a"
  charcoal-sidebar: "#2a2a2a"
  sidebar-muted: "#a2a3a5"
  ink: "#171717"
  ink-secondary: "#5f6164"
  ink-muted: "#6a6c6f"
  ink-dark: "#f0f0f0"
  ink-secondary-dark: "#b4b5b7"
  ink-muted-dark: "#9c9d9f"
  hairline: "#e0e0e0"
  hairline-dark: "#414141"
  link: "#004ccc"
  link-dark: "#a8c3f4"
  go-green: "#11702f"
  go-green-dark: "#25cb55"
  caution-amber: "#865000"
  caution-amber-dark: "#ffbd0a"
  alarm-red: "#b02a19"
  alarm-red-dark: "#f6877a"
typography:
  headline:
    fontFamily: "Inter, ui-sans-serif, system-ui, sans-serif"
    fontSize: "1.5rem"
    fontWeight: 700
    lineHeight: 1.333
  title:
    fontFamily: "Inter, ui-sans-serif, system-ui, sans-serif"
    fontSize: "1.125rem"
    fontWeight: 600
    lineHeight: 1.556
  body:
    fontFamily: "Inter, ui-sans-serif, system-ui, sans-serif"
    fontSize: "0.875rem"
    fontWeight: 400
    lineHeight: 1.429
  label:
    fontFamily: "Inter, ui-sans-serif, system-ui, sans-serif"
    fontSize: "0.75rem"
    fontWeight: 500
    lineHeight: 1.333
  micro:
    fontFamily: "Inter, ui-sans-serif, system-ui, sans-serif"
    fontSize: "11px"
    fontWeight: 600
    letterSpacing: "0.025em"
  hud-readout:
    fontFamily: "Inter, ui-sans-serif, system-ui, sans-serif"
    fontSize: "36px"
    fontWeight: 700
    lineHeight: 1
rounded:
  sm: "4px"
  md: "6px"
  lg: "8px"
  full: "9999px"
spacing:
  "1": "4px"
  "2": "8px"
  "3": "12px"
  "4": "16px"
  "6": "24px"
  "8": "32px"
components:
  button-primary:
    backgroundColor: "{colors.signal-blue}"
    textColor: "{colors.paper}"
    typography: "{typography.body}"
    rounded: "{rounded.sm}"
    padding: "8px 16px"
  button-primary-hover:
    backgroundColor: "{colors.signal-blue-hover}"
  button-secondary:
    backgroundColor: "{colors.paper-well}"
    textColor: "{colors.ink-secondary}"
    typography: "{typography.body}"
    rounded: "{rounded.sm}"
    padding: "8px 16px"
  button-secondary-hover:
    textColor: "{colors.signal-blue}"
  button-danger:
    backgroundColor: "{colors.alarm-red}"
    textColor: "{colors.paper}"
    rounded: "{rounded.sm}"
    padding: "8px 16px"
  card:
    backgroundColor: "{colors.paper}"
    rounded: "{rounded.sm}"
    padding: "24px"
  input:
    backgroundColor: "{colors.paper}"
    textColor: "{colors.ink}"
    typography: "{typography.body}"
    rounded: "{rounded.sm}"
    padding: "8px 12px"
  nav-item:
    textColor: "{colors.sidebar-muted}"
    typography: "{typography.body}"
    rounded: "{rounded.sm}"
    padding: "10px 12px"
  nav-item-active:
    backgroundColor: "{colors.signal-blue}"
    textColor: "{colors.paper}"
  badge-status:
    backgroundColor: "{colors.paper-well}"
    textColor: "{colors.ink-muted}"
    typography: "{typography.micro}"
    rounded: "{rounded.sm}"
    padding: "2px 6px"
---

# Design System: Argus

## Overview

**Creative North Star: "The Glovebox Console"**

Argus is a utility panel you open beside the car. You check it in a parking lot in full sun, on a phone, over a link that may drop at any moment. It is not a dashboard to admire. Everything on screen is a control, a reading, or a piece of footage, and nothing is decorative. Neutral surfaces carry the weight, and a single Signal Blue marks what is live or what you can press. The status colors (green, amber, red) speak only when the device has something to report.

The mood is calm, utilitarian, precise, and automotive. Calm means low noise: flat neutral planes, and color reserved for state. Utilitarian means every element earns its place on a phone screen. Precise means tight, consistent corners (4px almost everywhere), exact alignment, and instrument-like readouts. Automotive means the UI should feel at home next to a car's own screen without borrowing any carmaker's logos, fonts, or trade dress. The one place the console goes dark and dramatic is the video HUD, where white readouts float over footage.

Components are built on **shadcn/ui** (Radix primitives, copied into `web/src/components/ui/`), themed so they carry this system rather than shadcn's defaults: shadcn's semantic tokens (`--primary`, `--muted-foreground`, …) are set to the values below in `web/src/app/globals.css`, with three additions: `--success`, `--warning` and `--link`.

Light and dark themes are equal citizens. The theme follows the OS by default and can be overridden; the choice is stored in `localStorage` under `argus-theme`.

**Key Characteristics:**
- One accent (Signal Blue); green, amber, and red mean device state, never decoration.
- Flat neutral planes with light lift; shadows are small and functional.
- Tight 4px corners on almost everything; full rounding only for pills, dots, and spinners.
- Inter throughout, in a compact scale dominated by 14px and 12px.
- A charcoal sidebar that stays dark in both themes.
- Phone-first: the sidebar collapses to a drawer below 1024px.

## Colors

Neutral paper and graphite planes, with one electric blue and three state colors held in reserve.

### Primary
- **Signal Blue** (#005aff light, #1a66f5 dark; token `primary`): the only accent. It marks the active nav item, primary buttons, text selection, focus borders, and spinner heads. Hover is 90% opacity. Focus rings are full-strength `ring` (#005aff light, #2e78ff dark). Blue used as text is `link`: a deeper #004ccc in light mode and the softened #a8c3f4 in dark, so it passes 4.5:1 on every surface. Tinted backgrounds use 8% (light) or 12% (dark) Signal Blue.

### Neutral
- **Paper** (#ffffff) / **Graphite Card** (#242424; `card`): card and input surfaces.
- **Paper Recessed** (#fafafa) / **Graphite Recessed** (#1a1a1a; `background`): the app background behind cards.
- **Paper Well** (#f0f0f0) / **Graphite Well** (#2a2a2a; `muted`, `secondary`, `accent`): nested panels, secondary buttons, tag chips, and progress tracks.
- **Charcoal Sidebar** (#2a2a2a), with **Sidebar Muted** (#a2a3a5) labels: navigation chrome, identical in both themes.
- **Ink** (#171717 / #f0f0f0; `foreground`), **Ink Secondary** (#5f6164 / #b4b5b7; `secondary-foreground`), **Ink Muted** (#6a6c6f / #9c9d9f; `muted-foreground`): text hierarchy, each at least 4.5:1 on its card and well. Signal Blue used as text is `link` (#004ccc / #a8c3f4).
- **Hairline** (#e0e0e0 / #414141; `border`, `input`): borders, dividers, and scrollbar thumbs.

### State
Each state color has a light and a dark value, both chosen so the color reads as text on its own 12% tint, and a paired `*-foreground` for text on a solid fill (white in light mode, a near-black of the same hue in dark).
- **Go Green** (#11702f / #25cb55; `success`): healthy, connected, done. Its background tint is `success/12`.
- **Caution Amber** (#865000 / #ffbd0a; `warning`): warnings and Edit-mode notices.
- **Alarm Red** (#b02a19 / #f6877a; `destructive`): destructive actions, errors, and Sentry alerts.

### Named Rules
**The One Signal Rule.** Signal Blue is the only hue that means "act here" or "you are here." If a second color starts doing that job, it's wrong.

**The State-Only Rule.** Green, amber, and red appear only when they report real device or request state. Never use them for decoration or categories.

**The Sunlight Rule.** Muted text stays at or above 4.5:1 on its card (#6a6c6f on white, #9c9d9f on graphite). Field labels and timestamps get read in direct sun, so no lighter grays.

## Typography

**Sans:** Inter (`next/font`, self-hosted at build, `--font-inter`), with a system sans fallback. It is used for every role, the HUD included. Monospace appears only rarely (`font-mono` for IDs and paths).

The scale is compact and phone-sized. 14px body and 12px labels carry almost every screen. Weight, not size, does most of the hierarchy work.

### Hierarchy
- **Headline** (700, 24px, 32px line-height): page `<h1>`. Some pages use 20px.
- **Title** (600, 18px, 28px line-height): card and section `<h2>`.
- **Body** (400–500, 14px, 20px line-height): content, controls, nav items, buttons.
- **Label** (500, 12px, 16px line-height): field labels, metadata, timestamps, usually in Ink Muted.
- **Micro** (600, 11px minimum, uppercase, 0.025–0.05em tracking): status tags and section eyebrows on Paper Well chips.
- **HUD Readout** (700, 36px, line-height 1, white at 95%): the speed readout over video. It is paired with 11px, 600-weight, tracked labels at 70% white.

### Named Rules
**The Weight-Not-Size Rule.** Separate levels with weight (500, 600, 700) and ink tone before reaching for a larger size. The screen is a phone.

## Layout

- **Shell:** a fixed 240px charcoal sidebar (`--sidebar-width`) on the left from `lg` (1024px) up. Below that, a 256px slide-in drawer opens from a fixed hamburger at top-left, and `<main>` gets 64px of top padding to clear it. A 288px system panel (`--panel-width`) sits on the right. The body is a full-height flex row; `<main>` scrolls on its own.
- **Breakpoints:** Tailwind defaults, used sparingly: `sm` (640px), `lg` (1024px, the shell switch), `xl` (1280px).
- **Spacing rhythm:** 4px base. Cards pad 24px (16px when compact, 32–48px for empty states). Controls pad 8×12 or 8×16px. Gaps are mostly 8px, 12px, and 16px. Settings-style pages cap at `max-w-3xl` with 32px between sections.
- **Safe areas:** `viewport-fit=cover`, so fixed toasts and alerts use `env(safe-area-inset-*)` to clear the home indicator.

## Elevation & Depth

Depth is mostly tonal: a recessed background, white or graphite cards, and wells inside cards. Shadows add a light lift and grow only for things that float.

**Shadow Vocabulary**
- **Resting** (`shadow-sm`, `0 1px 3px rgb(0 0 0 / 0.1), 0 1px 2px -1px rgb(0 0 0 / 0.1)`): every card.
- **Hover** (`shadow-md`): media cards that respond to hover.
- **Floating** (`shadow-lg`): toasts, the Sentry alert, the mobile hamburger, and floating primary actions.
- **Drawer** (`shadow-2xl`): the mobile nav drawer, over a black 50% scrim with a small backdrop blur.
- **HUD** (`0 12px 32px rgba(0,0,0,0.35)`, with a white 10% hairline): the telemetry overlay on video.

### Named Rules
**The Float-Earns-Shadow Rule.** Only elements that sit above the page (toasts, alerts, drawers, the HUD) get more than `shadow-sm`.

## Shapes

- **Corners:** 4px (`--radius`; `rounded`, `rounded-sm`, `rounded-md` and `rounded-lg` all resolve to it) on cards, buttons, inputs, nav items, and tags. That covers almost everything. 6–8px (`rounded-xl`, `rounded-2xl`) shows up rarely (the login form and the floating Sentry alert); treat it as the exception.
- **Full rounding:** only for status pills, dots, avatars, progress tracks, and spinners.
- **Borders:** 1px Hairline on inputs, secondary buttons, and floating panels. Cards have no border and rely on tone and `shadow-sm`. The sidebar uses white 10% dividers.
- **Icons:** inline SVG, 24px viewBox, drawn at 20px, 1.75px stroke, round caps and joins. Nav icons rest at 60% opacity and go to 100% when active. `react-icons` covers the rest.

## Components

All standard controls come from shadcn/ui in `web/src/components/ui/` (Button, Card, Input, Label, Checkbox, Switch, Select, Dialog, AlertDialog, Sheet, Sonner, Badge, Progress, Table, Separator). The primitives were tuned to this system: 36px default control height, 4px corners, borderless cards with `shadow-sm`, a solid destructive button, and a black 50% scrim behind dialogs and the drawer. Confirmation prompts go through `useConfirm()` (`web/src/components/ConfirmDialog.tsx`), never `window.confirm()`; toasts go through `useToast().showToast()`, backed by Sonner (success fades after 3s; errors stay until dismissed with their close button). The confirm dialog and the mobile drawer are loaded on first use, so Radix's dialog code stays out of the first page load. On/off controls use `Switch` at 44×24px, a comfortable thumb target. Bespoke surfaces stay hand-built: the video player controls, the telemetry HUD, the map overlay, segmented toggles and list tiles. The player's control bars are always dark, so they carry the `dark` class to pick up the dark-theme tokens in either theme.

### Buttons
Compact and squared-off, they read as switches, not marketing calls to action.
- **Primary** (`Button`, default variant): Signal Blue fill, white 14px/500 text, 8×16px padding, 4px radius. Hover lifts to Signal Blue Hover (some instances use 90% opacity instead). Disabled is 50% opacity.
- **Secondary** (`variant="secondary"`): a Paper Well fill with a 1px Hairline border and Ink Secondary 14px/500–600 text. Hover moves the border and text to Signal Blue. A plain bordered variant without fill hovers to Paper Well.
- **Danger** (`variant="destructive"`): Alarm Red fill with `destructive-foreground` text. The icon-only danger variant is red text that gets a red-tint background on hover.
- **Icon buttons:** `size="icon"` (40px) for a thumb-sized hit area; `icon-sm` (32px) only in dense rows.

### Cards
`Card`: a white or graphite plane with a 4px radius, `shadow-sm`, 24px padding (16px with `size="sm"`), and no border. Media cards clip their content (`overflow-hidden`) and lift to `shadow-md` on hover.

### Inputs
`Input` and `Select`: full width, 36px tall, 1px Hairline border, 4px radius, 12px horizontal padding, 14px Ink text. On focus, the border turns Signal Blue with a soft Signal Blue ring. On/off settings use `Switch`; multi-select lists use `Checkbox`. Labels sit above in 12px Label style, or inline at 14px Ink Secondary for checkbox rows.

### Navigation
The charcoal sidebar has a wordmark (17px, 600, wide tracking, white) and mode pills at the top. Nav items are 14px/500 with 10×12px padding and a 4px radius, Sidebar Muted at rest. Hover adds a 6% white wash and white text. Active is a solid Signal Blue fill with white text. Disabled items are 50% opacity and ignore pointer events.

### Badges and Pills
- **Status tag:** a Paper Well chip, 11px uppercase Micro text in Ink Muted, 2×6px padding, 4px radius.
- **State tint:** state color text on its tint background (Go Green on its 12% tint, for example).
- **Mode pill (sidebar):** fully rounded, 11px. Outlined in white 15% at rest; a solid Signal Blue fill when it marks the current mode.

### Feedback
- **Spinner:** a 32px ring, 4px Hairline border with a Signal Blue head. It keeps spinning under reduced motion, because it's the only sign a request on a flaky link is still alive.
- **Toast** (Sonner, bottom-center, inside the safe area): a solid Go Green fill that self-dismisses after 3s, or a solid Alarm Red fill that stays until dismissed.
- **Sentry alert:** a floating card (`shadow-lg`, Hairline border, 8px radius) placed inside the safe area.
- **Confirm dialog** (`AlertDialog` via `useConfirm`): "Are you sure?" title, the original message as description, Cancel plus a confirm button that is destructive for deletes, forgets and clears.

### Signature: Telemetry HUD
A dark overlay on footage with a white 10% hairline and a deep shadow. The 36px bold speed readout sits in the middle, with tracked 11px labels and 28px round indicator buttons. Active indicators light green (#25c05a); inactive ones dim to 30% white. Its scale is user-configurable (`viewer_prefs`).

## Do's and Don'ts

### Do:
- **Do** use Signal Blue (#005aff / #2e78ff) for the single most important action and the active location, and nowhere else.
- **Do** use the shadcn primitives in `components/ui/` for standard controls, and the semantic color utilities (`bg-primary`, `text-muted-foreground`, `bg-success/12`, …) so light and dark themes stay in step.
- **Do** keep corners at 4px for cards, buttons, inputs, and tags.
- **Do** keep muted text at or above 4.5:1 on its surface (#6a6c6f on white, #9c9d9f on graphite).
- **Do** give icon-only controls at least 10px padding around a 20px icon.
- **Do** keep the spinner moving under reduced motion, and cut every other transition to near-zero.
- **Do** self-host every font and asset; the console must render with no internet.

### Don't:
- **Don't** introduce a second accent hue, or use green, amber, or red for anything but real state.
- **Don't** add borders to cards; depth comes from tone and `shadow-sm`.
- **Don't** reach for more than `shadow-sm` on anything that doesn't float above the page.
- **Don't** call `window.confirm()` or hand-roll a modal overlay; use `useConfirm()` or `Dialog`.
- **Don't** hardcode hex values in components when a token exists. The few existing ones in the HUD and map are exceptions, not precedent.
- **Don't** use Tesla logos, fonts, or trade dress.
- **Don't** load fonts, scripts, or images from a CDN at runtime.
