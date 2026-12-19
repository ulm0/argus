"use client";

import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { SystemStatus } from "@/components/SystemPanel";

/** The phone's device sheet, opened from the status pill in the top bar. */
export default function StatusSheet({
  open,
  onOpenChange,
  returnFocusTo,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  returnFocusTo: React.RefObject<HTMLButtonElement | null>;
}) {
  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent
        side="bottom"
        onCloseAutoFocus={(e) => {
          e.preventDefault();
          returnFocusTo.current?.focus();
        }}
        className="max-h-[88dvh] gap-0 overflow-y-auto rounded-t-3xl bg-background pb-[max(1rem,env(safe-area-inset-bottom))] lg:hidden"
      >
        <SheetHeader className="px-5 pt-5 pb-3">
          <SheetTitle className="text-xl font-extrabold">Device</SheetTitle>
          <SheetDescription>Mode, connections and power.</SheetDescription>
        </SheetHeader>
        <div className="px-5">
          <SystemStatus active={open} />
        </div>
      </SheetContent>
    </Sheet>
  );
}
