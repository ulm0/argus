import type { Metadata, Viewport } from "next";
import { Schibsted_Grotesk } from "next/font/google";
import { ThemeProvider } from "@/components/ThemeProvider";
import AuthGate from "@/components/AuthGate";
import AppShell from "@/components/AppShell";
import SentryAlert from "@/components/SentryAlert";
import { ToastProvider } from "@/components/Toast";
import { ConfirmProvider } from "@/components/ConfirmDialog";
import "./globals.css";

const appFont = Schibsted_Grotesk({
  variable: "--font-app",
  subsets: ["latin"],
  display: "swap",
});

export const metadata: Metadata = {
  title: "Argus",
  description: "Dashcam & Sentry Mode manager for Tesla vehicles",
  icons: { icon: "/favicon.ico" },
};

export const viewport: Viewport = {
  width: "device-width",
  initialScale: 1,
  // Required for env(safe-area-inset-*) to resolve, so fixed-position toasts and
  // alerts clear the home indicator on notched phones.
  viewportFit: "cover",
  themeColor: [
    { media: "(prefers-color-scheme: light)", color: "#e3e4ec" },
    { media: "(prefers-color-scheme: dark)", color: "#272a3a" },
  ],
};

export default function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  return (
    <html lang="en" className={`${appFont.variable} h-full antialiased`} suppressHydrationWarning>
      <head>
        <script
          dangerouslySetInnerHTML={{
            __html: `(function(){try{var t=localStorage.getItem("argus-theme");if(t==="dark"||(t!=="light"&&matchMedia("(prefers-color-scheme:dark)").matches))document.documentElement.classList.add("dark")}catch(e){}})()`,
          }}
        />
      </head>
      <body className="h-dvh overflow-hidden bg-background text-foreground">
        <ThemeProvider>
          <AuthGate>
            <ToastProvider>
              <ConfirmProvider>
                <AppShell>{children}</AppShell>
                <SentryAlert />
              </ConfirmProvider>
            </ToastProvider>
          </AuthGate>
        </ThemeProvider>
      </body>
    </html>
  );
}
