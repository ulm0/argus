"use client";

import { Sheet, SheetContent, SheetTitle } from "@/components/ui/sheet";

/** The below-lg navigation drawer. Loaded on first open (see Sidebar) so the
 *  Radix dialog stack stays off every page's initial download. */
export default function MobileNavDrawer({
  open,
  onOpenChange,
  returnFocusTo,
  children,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** The control that opened the drawer; focus goes back to it on close. */
  returnFocusTo: React.RefObject<HTMLButtonElement | null>;
  children: React.ReactNode;
}) {
  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent
        side="left"
        aria-describedby={undefined}
        onCloseAutoFocus={(e) => {
          e.preventDefault();
          returnFocusTo.current?.focus();
        }}
        className="gap-0 border-white/10 bg-sidebar text-sidebar-foreground shadow-2xl data-[side=left]:w-64 data-[side=left]:sm:max-w-none lg:hidden [&>[data-slot=sheet-close]]:hover:bg-white/[0.06] [&>[data-slot=sheet-close]]:hover:text-white"
      >
        <SheetTitle className="sr-only">Navigation</SheetTitle>
        {children}
      </SheetContent>
    </Sheet>
  );
}
