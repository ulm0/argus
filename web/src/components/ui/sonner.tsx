"use client"

import { Toaster as Sonner, type ToasterProps } from "sonner"
import { CircleCheckIcon, InfoIcon, TriangleAlertIcon, OctagonXIcon, Loader2Icon } from "lucide-react"
import { useTheme } from "@/components/ThemeProvider"

const Toaster = ({ ...props }: ToasterProps) => {
  const { resolvedTheme } = useTheme()

  return (
    <Sonner
      theme={resolvedTheme}
      className="toaster group"
      icons={{
        success: <CircleCheckIcon className="size-4" />,
        info: <InfoIcon className="size-4" />,
        warning: <TriangleAlertIcon className="size-4" />,
        error: <OctagonXIcon className="size-4" />,
        loading: <Loader2Icon className="size-4 animate-spin" />,
      }}
      style={
        {
          "--normal-bg": "var(--popover)",
          "--normal-text": "var(--popover-foreground)",
          "--normal-border": "var(--border)",
          "--border-radius": "var(--radius)",
        } as React.CSSProperties
      }
      toastOptions={{
        // Solid state fills, as before the migration: a pale tint is unreadable
        // on a phone in direct sun. The close button sits on the right edge.
        classNames: {
          toast: "cn-toast !pr-12",
          success: "!bg-success !text-success-foreground !border-transparent",
          error: "!bg-destructive !text-destructive-foreground !border-transparent",
          closeButton:
            "!left-auto !right-1 !top-1/2 !size-9 !-translate-y-1/2 !translate-x-0 !border-0 !bg-transparent !text-current !opacity-70 hover:!opacity-100 [&_svg]:!size-4",
        },
      }}
      {...props}
    />
  )
}

export { Toaster }
