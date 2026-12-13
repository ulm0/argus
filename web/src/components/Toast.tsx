"use client";

import { toast } from "sonner";
import { Toaster } from "@/components/ui/sonner";

interface ToastApi {
  /** Show a transient message. Success toasts self-dismiss; errors stay until dismissed. */
  showToast: (msg: string, ok?: boolean) => void;
}

const SUCCESS_MS = 3000;

function showToast(msg: string, ok = true) {
  if (ok) {
    toast.success(msg, { duration: SUCCESS_MS });
  } else {
    // Errors persist: on a phone in the sun a 3s failure message is the same
    // as no message at all, and failures are the ones worth reading.
    toast.error(msg, { duration: Infinity, closeButton: true });
  }
}

const api: ToastApi = { showToast };

/** useToast returns the app-wide toast dispatcher. */
export function useToast(): ToastApi {
  return api;
}

export function ToastProvider({ children }: { children: React.ReactNode }) {
  return (
    <>
      {children}
      <Toaster
        position="bottom-center"
        richColors
        offset={{ bottom: "max(1.5rem, env(safe-area-inset-bottom))" }}
        mobileOffset={{ bottom: "max(1rem, env(safe-area-inset-bottom))" }}
      />
    </>
  );
}
