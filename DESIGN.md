---
name: Argus
description: Your car's footage, on your Pi, in your pocket.
colors:
  indigo: "#2c3c8f"
  indigo-ink: "#ffffff"
  indigo-dark: "#aab6f5"
  indigo-ink-dark: "#141a3d"
  page: "#f7f7fb"
  card: "#ffffff"
  well: "#eceef5"
  well-ink: "#2a2e45"
  ink: "#171a2b"
  ink-muted: "#55596e"
  section-muted: "#3f4359"
  hairline: "#dfe1ea"
  field-edge: "#cfd2de"
  page-dark: "#14161f"
  card-dark: "#1c1f2b"
  well-dark: "#262a3a"
  ink-dark: "#eceef6"
  ink-muted-dark: "#a6aabd"
  section-muted-dark: "#c9ccdb"
  hairline-dark: "#2e3244"
  field-edge-dark: "#3a3f55"
  tint-lilac-grey: "#e3e4ec"
  tint-periwinkle: "#cdd7f6"
  tint-butter: "#f4e2ad"
  tint-rose: "#f2cbd7"
  tint-mint: "#c6e5d8"
  tint-peach: "#f6d5c3"
  tint-sky: "#c9e6f2"
  tint-lilac: "#ddd5f2"
  tint-lilac-grey-dark: "#272a3a"
  tint-periwinkle-dark: "#26305c"
  tint-butter-dark: "#463a16"
  tint-rose-dark: "#4a2433"
  tint-mint-dark: "#1d4236"
  tint-peach-dark: "#4b2e21"
  tint-sky-dark: "#1c3d4a"
  tint-lilac-dark: "#342a52"
  success: "#11702f"
  success-dark: "#25cb55"
  warning: "#865000"
  warning-dark: "#ffbd0a"
  destructive: "#b02a19"
  destructive-dark: "#f6877a"
typography:
  display:
    fontFamily: "Schibsted Grotesk, ui-sans-serif, system-ui, sans-serif"
    fontSize: "2.25rem"
    fontWeight: 800
    lineHeight: 1.1
    letterSpacing: "-0.02em"
  wordmark:
    fontFamily: "Schibsted Grotesk, ui-sans-serif, system-ui, sans-serif"
    fontSize: "1.25rem"
    fontWeight: 800
    letterSpacing: "-0.01em"
  title:
    fontFamily: "Schibsted Grotesk, ui-sans-serif, system-ui, sans-serif"
    fontSize: "1.125rem"
    fontWeight: 700
    lineHeight: 1.375
  lede:
    fontFamily: "Schibsted Grotesk, ui-sans-serif, system-ui, sans-serif"
    fontSize: "1rem"
    fontWeight: 500
  body:
    fontFamily: "Schibsted Grotesk, ui-sans-serif, system-ui, sans-serif"
    fontSize: "15px"
    fontWeight: 400
  label:
    fontFamily: "Schibsted Grotesk, ui-sans-serif, system-ui, sans-serif"
    fontSize: "15px"
    fontWeight: 600
  meta:
    fontFamily: "Schibsted Grotesk, ui-sans-serif, system-ui, sans-serif"
    fontSize: "0.875rem"
    fontWeight: 400
  tab-label:
    fontFamily: "Schibsted Grotesk, ui-sans-serif, system-ui, sans-serif"
    fontSize: "13px"
    fontWeight: 600
  badge:
    fontFamily: "Schibsted Grotesk, ui-sans-serif, system-ui, sans-serif"
    fontSize: "0.75rem"
    fontWeight: 600
rounded:
  md: "10px"
  lg: "12px"
  xl: "16px"
  2xl: "20px"
  3xl: "24px"
  4xl: "32px"
  full: "9999px"
spacing:
  page: "20px"
  page-lg: "32px"
  stack: "20px"
  card: "24px"
  card-sm: "16px"
  sidebar: "256px"
  panel: "300px"
components:
  button-primary:
    backgroundColor: "{colors.indigo}"
    textColor: "{colors.indigo-ink}"
    typography: "{typography.label}"
    rounded: "{rounded.xl}"
    padding: "0 16px"
    height: "40px"
  button-outline:
    backgroundColor: "{colors.card}"
    textColor: "{colors.ink}"
    rounded: "{rounded.xl}"
    padding: "0 16px"
    height: "40px"
  button-secondary:
    backgroundColor: "{colors.well}"
    textColor: "{colors.well-ink}"
    rounded: "{rounded.xl}"
    height: "40px"
  card:
    backgroundColor: "{colors.card}"
    textColor: "{colors.ink}"
    rounded: "{rounded.2xl}"
    padding: "{spacing.card}"
  input:
    backgroundColor: "{colors.card}"
    textColor: "{colors.ink}"
    rounded: "{rounded.xl}"
    padding: "0 14px"
    height: "40px"
  tabs-list:
    backgroundColor: "{colors.well}"
    textColor: "{colors.ink-muted}"
    rounded: "{rounded.xl}"
    height: "44px"
  tabs-trigger-active:
    backgroundColor: "{colors.indigo}"
    textColor: "{colors.indigo-ink}"
    rounded: "{rounded.lg}"
  badge-success:
    textColor: "{colors.success}"
    typography: "{typography.badge}"
    rounded: "{rounded.4xl}"
    height: "24px"
  badge-warning:
    textColor: "{colors.warning}"
    typography: "{typography.badge}"
    rounded: "{rounded.4xl}"
    height: "24px"
  bottom-tab-active:
    backgroundColor: "{colors.card}"
    textColor: "{colors.indigo}"
    typography: "{typography.tab-label}"
    rounded: "{rounded.xl}"
    height: "56px"
  bottom-tab:
    textColor: "{colors.section-muted}"
    typography: "{typography.tab-label}"
    rounded: "{rounded.xl}"
    height: "48px"
  mode-pill:
    backgroundColor: "{colors.ink}"
    textColor: "{colors.page}"
    rounded: "{rounded.full}"
    height: "36px"
---

# Design System: Argus

## Overview

**Creative North Star: "Section Colours, Soft"**

Every section of Argus owns one pale colour, so you know where you are by colour alone before you read a word. Videos is periwinkle, Chimes butter, Light shows rose, Music mint, Wraps peach, Analytics sky, Cleanup lilac, and Home, Logs and Settings a quiet lilac-grey. The tint paints the phone's top bar, the page's header band, the bottom tab bar and the sidebar chip; the browser chrome (`theme-color`) is set to it at runtime so the top of the phone runs into the band without a seam. Ink stays dark on every tint. A single deep indigo carries everything that is selected, primary or focused, and it is the same indigo in every section.

Each page opens on its tinted header band: a big, heavy Schibsted Grotesk title and a one-line summary, ending in a soft white sheet whose top edge is rounded at 24px. Work happens on that sheet, in flat white cards with a hairline ring. The status colours (green, amber, red) speak only when the device has something to report. The look refuses the grey admin template with one blue accent, and it refuses sci-fi: the video stage and its HUD stay dark and calm.

Controls are shadcn/ui, all of them, restyled through the semantic tokens in `web/src/app/globals.css` (with `--success`, `--warning`, `--link` and the `--section` family added). Light and dark are equal citizens: the theme follows the OS and can be overridden (`localStorage` key `argus-theme`), and in dark mode every tint becomes a deep, saturated version of itself under light ink.

**Key Characteristics:**
- One pale tint per section; dark ink on every tint; one deep indigo for primary, selected and focus.
- Every page starts with a tinted header band that ends in a 24px rounded sheet.
- Phone: tinted top bar, tinted bottom tab bar with the active tab lifted onto a card in indigo, a menu drawer for the rest.
- Desktop: a white sidebar with a tint chip per page, plus a Device panel at xl.
- Flat cards with a hairline ring; shadows only on things that float.
- Schibsted Grotesk throughout, 15px body, 40px controls, soft 16px control corners.

## Colors

Pale, friendly tints carry place; one deep indigo carries action; everything else is a cool near-white or near-black.

### Primary
- **Deep Indigo** (#2c3c8f light, #aab6f5 dark): primary buttons, the active segment of tabs and toggles, the active bottom tab's icon and label, slider range and thumb edge, calendar selection, links, focus rings and text selection. 9.8:1 on white.

### Section Tints
Each maps to a `--tint-*` token and is applied by `data-section` (from `web/src/lib/sections.ts`) through the single `--section` variable.
- **Lilac Grey** (#e3e4ec / #272a3a): Home, Logs, Settings; also the default `theme-color`.
- **Periwinkle** (#cdd7f6 / #26305c): Videos.
- **Butter** (#f4e2ad / #463a16): Chimes.
- **Rose** (#f2cbd7 / #4a2433): Light shows.
- **Mint** (#c6e5d8 / #1d4236): Music.
- **Peach** (#f6d5c3 / #4b2e21): Wraps.
- **Sky** (#c9e6f2 / #1c3d4a): Analytics.
- **Lilac** (#ddd5f2 / #342a52): Cleanup.

On tints, text is **Section Ink** (#171a2b light, #eceef6 dark, at least 9.6:1 on every tint) and secondary text is **Section Muted** (#3f4359 light, #c9ccdb dark, at least 6.6:1 on every tint).

### Neutral
- **Page** (#f7f7fb / #14161f): the sheet and the main background.
- **Card** (#ffffff / #1c1f2b): cards, sidebar, inputs, outline buttons, popovers.
- **Well** (#eceef5 / #262a3a): secondary buttons, tab lists, muted fills, skeletons.
- **Ink** (#171a2b / #eceef6): all body text; also the fill of the status pill.
- **Ink Muted** (#55596e / #a6aabd): field help, timestamps, descriptions; 6.5:1 on the page, 6.0:1 on the well.
- **Hairline** (#dfe1ea / #2e3244): card rings, dividers, sidebar edge.
- **Field Edge** (#cfd2de / #3a3f55): input, select and outline-button borders; scrollbar thumb.

### Status
- **Success** (#11702f / #25cb55), **Warning** (#865000 / #ffbd0a), **Destructive** (#b02a19 / #f6877a). Badges and alerts use them as text on a 12% wash of themselves.

### Named Rules
**The Colour Is the Place Rule.** A tint means "you are in this section". It paints the top bar, the header band, the bottom bar, the sidebar chip and the active sidebar row, and nothing else; it never marks state or emphasis.

**The One Indigo Rule.** Selection, the main action and keyboard focus are always Deep Indigo, in every section and both themes. No section re-colours its buttons or tabs to match its tint.

**The Dark Ink Rule.** Text on a tint is Section Ink or Section Muted, never white and never a darker shade of the tint itself.

**The State Speaks Rule.** Green, amber and red appear only when they report real device or file state (mode, connection, stale data, destructive actions).

## Typography

**Font:** Schibsted Grotesk (via `next/font/google`, self-hosted into the build, exposed as `--font-app`), with `ui-sans-serif, system-ui, sans-serif` fallback. One family for everything; weight does the hierarchy work, from 400 body to 800 titles. `font-mono` appears only for raw machine values such as an IP address.

### Hierarchy
- **Display** (800, 36px phone / 40px desktop, line-height 1.1, -0.02em, balanced): the page title in the header band. One per page.
- **Wordmark** (800, 20px, -0.01em): "Argus" beside the eye mark in the top bar, sidebar and drawer.
- **Title** (700, 18px, snug; 16px in small cards): card titles; panel and sheet headings ("Device") go to 800.
- **Lede** (500, 16px, Section Muted, max 65ch): the one-line summary under the page title.
- **Label** (600, 15px): buttons, tabs, toggles, row labels, list-item names (list names step up to 700 at 16px).
- **Body** (400, 15px; inputs 16px on phones so iOS does not zoom): paragraphs and field values.
- **Meta** (400, 14px, Ink Muted): descriptions, helper copy, timestamps.
- **Tab label** (600, 13px): bottom tab bar captions.
- **Badge** (600, 12px): badges and counts.

### Named Rules
**The Proportional Figures Rule.** Never use `tabular-nums`. Schibsted Grotesk's tabular figures space out the colons and points in times, sizes and dBm readings; numbers stay proportional everywhere.

## Layout

Phone-first, with one breakpoint for the shell and one for the Device panel.

- **Phone (below 1024px):** a 56px tinted top bar (menu button, wordmark, status pill), the scrolling page, and a tinted bottom tab bar holding Home, Videos, Chimes, Shows and Music. Everything else lives in the left drawer (288px wide) opened from the menu button. The status pill opens a bottom sheet with the Device view. Safe-area insets pad the bottom bar.
- **Desktop (1024px and up):** a 256px white sidebar listing all ten pages, the page in the middle, and from 1280px a 300px Device panel on the right with the live mode, connections and power.
- **Page:** padding 20px (32px on desktop), sections stacked 20px apart. The header band bleeds out of that padding so the tint runs edge to edge, then the 24px rounded sheet starts underneath.
- **Cards:** 24px internal spacing (16px for the `sm` size); grids of cards step to two columns at `sm` or `xl` as the content allows.
- **Lists:** event and file rows are single cards in a one-column list on phones, two columns at desktop width.

### Named Rules
**The Band and Sheet Rule.** Every page begins with `PageHeader`: the tinted band with the title, the one-line summary and at most a few small actions, ending in the rounded sheet. No page starts straight on white.

## Elevation & Depth

Flat. Surfaces separate by colour (tint, page, card, well) and by a 1px hairline ring, not by shadow.

**Shadow Vocabulary:**
- `shadow-sm` on the active segment of a tab list, to seat it in the well.
- `shadow-md` plus a 10% ink ring on popovers and select menus.
- `shadow-lg` on floating things over content: the Sentry alert card, the "reconnecting" pill, the sticky bulk-delete button in Videos.
- `shadow-2xl` on the navigation drawer.

### Named Rules
**The Hairline Rule.** A card is white on the page with a 1px Hairline ring (`ring-1 ring-border`) and no shadow. Only layers that float above the page get a shadow.

## Shapes

Soft and friendly, built from a 12px base radius (`--radius: 0.75rem`).

- **10px:** small (`sm`, `xs`) buttons, toggles and selects, calendar cells, inline code.
- **12px:** tab triggers, sidebar icon chips, select and popover menus.
- **16px:** buttons, inputs, selects, textareas, tab lists, toggle groups, list rows inside cards, bottom tabs, sidebar rows, thumbnails.
- **20px:** cards, alerts, event rows, skeletons.
- **24px:** the top edge of the content sheet and the phone's bottom sheet.
- **Full:** badges, the status pill, filter chips, slider track and thumb, status dots.

Borders are 1px: Hairline on cards and dividers, Field Edge on inputs and outline controls.

## Components

All controls are shadcn/ui primitives from `web/src/components/ui/`, restyled through tokens. Hand-built controls are not part of the system.

### Buttons
Solid, soft, 40px tall. **Primary** is Deep Indigo with white label, 90% on hover. **Outline** is a white card with a Field Edge border, well on hover; on a tinted band it goes 70% card (`bg-card/70`) so the tint shows through. **Secondary** is the well, turning to the section tint on hover. **Ghost** is bare, well on hover. **Destructive** is solid red. Sizes: 36px (`sm`), 40px (default), 48px (`lg`), icon 40/44px. Focus: Indigo border plus a 3px Indigo ring at 50%. Pressed: 1px nudge down. Disabled: 50% opacity.

### Status pill
The one inverted element: an Ink-filled full pill (Page-coloured text) in the phone top bar with a coloured dot (green Present, amber Edit, muted otherwise) and the mode label. Tapping it opens the Device sheet.

### Cards
Flat white, 20px corners, hairline ring, 24px spacing (16px `sm`). Titles 18px bold, descriptions 14px muted. Footers sit on a 50% well with a hairline top.

### Inputs and selects
40px, white, Field Edge border, 16px corners, 14px side padding, 16px text on phones and 15px from `md`. Focus: Indigo border plus 3px ring. Invalid: red border and ring. Select and popover menus are white with 12px corners, `shadow-md` and a 10% ink ring. Textareas follow inputs (dark: 30% field-edge fill).

### Tabs, toggles and toggle groups
Tab lists are a 44px well with 4px inset; the active trigger fills Deep Indigo with white text. Toggles and toggle-group items fill Deep Indigo when on. Toggle groups with `spacing={0}` join into one segmented control (USB mode Present/Edit, hotspot mode); filter chips are `outline` toggle-group items rounded full.

### Badges and alerts
Badges are 24px full pills, 12px semibold. `success`, `warning` and `destructive` are coloured text on a 12% wash; a leading dot marks live state. Alerts are 20px-corner boxes; `warning` uses a 12% amber wash with a 40% amber border.

### Slider and calendar
Slider: 8px full-round Well track, Indigo range, 20px card-white thumb with a 2px Indigo edge. Calendar: 28px cells at 10px corners, selected day solid Indigo, range middle in the well.

### Navigation
- **Phone top bar:** 56px, section tint, ghost menu button (44px), wordmark, status pill at the right.
- **Bottom tab bar (signature):** the whole bar wears the section tint. Inactive tabs are 48px, transparent, Section Muted icon and 13px label. The active tab lifts to 56px onto a white card with 16px corners, in Deep Indigo with a heavier icon stroke.
- **Sidebar and drawer rows:** 48px ghost rows, 16px semibold, each with a 32px chip filled in that page's tint holding its icon. The active row fills with its section tint and its chip turns 70% card.

### Video stage and HUD
The player and its HUD stay dark in both themes: black at 60-65% with a light blur, a 10% white border, white readouts (speed in 36px weight 800) and 75-90% white secondary text. Calm and legible, no glow, no scanlines, no sci-fi chrome.

## Do's and Don'ts

### Do:
- **Do** use shadcn/ui primitives from `web/src/components/ui/` for every control: buttons, tabs, toggles, inputs, selects, sliders, popovers, calendars, sheets. 100% shadcn is a user requirement.
- **Do** start every page with `PageHeader` so the tinted band (36/40px weight 800 title) ends in the 24px rounded sheet.
- **Do** register a new page in `NAV_ITEMS` with a section, so it gets its tint, its sidebar chip and its `theme-color`.
- **Do** use Deep Indigo (#2c3c8f / #aab6f5) for the primary action, the selected state and focus in every section.
- **Do** keep text on tints in Section Ink and Section Muted.
- **Do** keep cards flat: white, 20px corners, 1px Hairline ring.
- **Do** keep 40px as the default control height and 15px as the label size.
- **Do** keep every font and asset self-hosted; the console must work on the Pi's offline access point.
- **Do** check both themes, and hold WCAG AA contrast as the floor for a phone read in direct sun.

### Don't:
- **Don't** hand-roll a control that shadcn/ui provides, or add a second component library.
- **Don't** use `tabular-nums`; Schibsted's tabular figures space out punctuation.
- **Don't** use a tint for state, emphasis or decoration outside the band, bars and nav chips.
- **Don't** put white or tint-coloured text on a tint.
- **Don't** add shadows to cards or rows that sit on the page.
- **Don't** give a section its own accent colour for buttons or tabs.
- **Don't** dress the video stage or HUD in sci-fi: no glows, scanlines, neon or grid overlays.
- **Don't** load anything from a CDN at runtime.
