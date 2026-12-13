"use client";

import { createContext, useCallback, useContext, useRef, useState } from "react";
import dynamic from "next/dynamic";

// The dialog UI (Radix AlertDialog) loads on the first confirm() call, keeping
// it off every page's initial download.
const ConfirmDialogView = dynamic(() => import("./ConfirmDialogView"), { ssr: false });

export interface ConfirmOptions {
  /** Dialog heading. Defaults to "Are you sure?". */
  title?: string;
  /** Label of the confirming button. Defaults to "Continue", or "Delete" when destructive. */
  confirmLabel?: string;
  /** Style the confirming button as a destructive action. */
  destructive?: boolean;
}

type ConfirmFn = (message: string, options?: ConfirmOptions) => Promise<boolean>;

const ConfirmContext = createContext<ConfirmFn>(async () => false);

/**
 * useConfirm returns an async replacement for window.confirm():
 *   if (!(await confirm("Delete this file?", { destructive: true }))) return;
 */
export function useConfirm(): ConfirmFn {
  return useContext(ConfirmContext);
}

export interface Pending extends ConfirmOptions {
  message: string;
}

export function ConfirmProvider({ children }: { children: React.ReactNode }) {
  const [pending, setPending] = useState<Pending | null>(null);
  const [everOpened, setEverOpened] = useState(false);
  const resolver = useRef<((ok: boolean) => void) | null>(null);

  const confirm = useCallback<ConfirmFn>((message, options) => {
    // A second request while one is open answers the first with "no".
    resolver.current?.(false);
    setEverOpened(true);
    setPending({ message, ...options });
    return new Promise<boolean>((resolve) => {
      resolver.current = resolve;
    });
  }, []);

  const settle = (ok: boolean) => {
    resolver.current?.(ok);
    resolver.current = null;
    setPending(null);
  };

  return (
    <ConfirmContext value={confirm}>
      {children}
      {everOpened && <ConfirmDialogView pending={pending} onSettle={settle} />}
    </ConfirmContext>
  );
}
