---
version: 1
slug: "web-src-app-layout-tsx"
primary_target: "web/src/app/layout.tsx"
related_targets: []
---

Scope: whole Argus web console (Next.js static export in web/). Mode: Operate. Lead screen: Videos on a phone.
Audience/job: Tesla owners on a phone beside the parked car: find and watch events, manage USB media, keep the Pi healthy.
Constraints: fully offline (self-hosted fonts), light on a Pi Zero, light + dark themes, 100% shadcn/ui components for controls (user's words: "asegurate de usar 100% shadcn components").

## Direction contract

THESIS: Every section owns a soft colour, so you always know where you are by colour alone; refuses the grey admin template with one blue accent.

OWN-WORLD: Pale section tints with dark ink: periwinkle Videos, butter Chimes, rose Light shows, mint Music, peach Wraps, sky Analytics, lilac-grey Home and system pages. One deep indigo carries the selected tab, primary buttons and focus. Content sits on a soft white sheet with a 24px rounded top edge over the tinted band. Schibsted Grotesk throughout, 15-16px body, 40px controls, 12-16px radii, flat surfaces with a hairline ring instead of shadows.

STORY: The visitor opens Argus, reads the status pill ("Recording" / "Editing") and the page band, taps a bottom tab (Home, Videos, Chimes, Shows, Music) or the menu for the rest, and works on the sheet below.

FIRST VIEWPORT: Phone: section-tinted top bar (menu button, Argus, status pill) flowing into a tinted band with a 36-40px h1 and one-line summary; the white sheet starts below with rounded top; a tinted bottom tab bar with the current tab raised in deep indigo text on its tint. Desktop: a light sidebar with all ten pages, the active item filled with its section tint; the same band + sheet in main; system panel on the right at xl.

FORM: The round-2 card "Section colours" (challenger 3 position in the bolder re-roll hand was "C", user-steered to the soft palette "C2"). seed:1a4378b56d6b7593 (re-roll 1, bolder register; user picked the steered variant).

FINISH: "unreviewed and undocumented is unfinished; this build ends with the finish review, the verdict, DESIGN.md, and every shipping raster carrying its provenance"
