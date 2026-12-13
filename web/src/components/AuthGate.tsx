"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import * as api from "@/lib/api";
import { UNAUTHORIZED_EVENT } from "@/lib/api";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";

type Phase = "loading" | "authed" | "login";

export default function AuthGate({ children }: { children: React.ReactNode }) {
  const [phase, setPhase] = useState<Phase>("loading");
  const [usingDefault, setUsingDefault] = useState(false);
  // Once the app has rendered, a mid-session 401 shows the form as an overlay
  // instead of unmounting the app — otherwise an expiring session silently
  // discards whatever the user was half-way through typing.
  const wasAuthed = useRef(false);

  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    let cancelled = false;
    api
      .getAuthStatus()
      .then((s) => {
        if (cancelled) return;
        setUsingDefault(s.using_default);
        setPhase(!s.enabled || s.authenticated ? "authed" : "login");
      })
      // If the (open) status endpoint is unreachable, optimistically render the
      // app; any subsequent 401 will flip us to the login screen.
      .catch(() => !cancelled && setPhase("authed"));
    return () => {
      cancelled = true;
    };
  }, []);

  useEffect(() => {
    if (phase === "authed") wasAuthed.current = true;
  }, [phase]);

  // Any API 401 anywhere re-prompts for login.
  useEffect(() => {
    const onUnauthorized = () => setPhase("login");
    window.addEventListener(UNAUTHORIZED_EVENT, onUnauthorized);
    return () => window.removeEventListener(UNAUTHORIZED_EVENT, onUnauthorized);
  }, []);

  const onSubmit = useCallback(
    async (e: React.FormEvent) => {
      e.preventDefault();
      setSubmitting(true);
      setError(null);
      try {
        const res = await api.login(username, password);
        setUsingDefault(res.using_default);
        setPassword("");
        setPhase("authed");
      } catch (e) {
        setError(
          e instanceof api.ApiError && e.status === 401
            ? "Invalid username or password"
            : "Couldn't reach the device — check your Wi-Fi connection",
        );
      } finally {
        setSubmitting(false);
      }
    },
    [username, password],
  );

  if (phase === "loading") {
    return (
      <div className="flex h-screen w-full items-center justify-center text-muted-foreground">
        Loading…
      </div>
    );
  }

  const loginForm = (
    <Card className="w-full max-w-sm gap-0 rounded-xl border border-border p-6">
      <form onSubmit={onSubmit}>
          <h1 className="mb-1 text-xl font-semibold text-foreground">Argus</h1>
          <p className="mb-5 text-sm text-muted-foreground">Sign in to continue</p>

          <div className="mb-3">
            <Label htmlFor="auth-username" className="mb-1 text-xs font-medium text-secondary-foreground">
              Username
            </Label>
            <Input
              id="auth-username"
              type="text"
              autoComplete="username"
              value={username}
              onChange={(e) => setUsername(e.target.value)}
              className="h-9 bg-background px-3 text-foreground dark:bg-background"
              autoFocus
            />
          </div>

          <div className="mb-4">
            <Label htmlFor="auth-password" className="mb-1 text-xs font-medium text-secondary-foreground">
              Password
            </Label>
            <Input
              id="auth-password"
              type="password"
              autoComplete="current-password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              className="h-9 bg-background px-3 text-foreground dark:bg-background"
            />
          </div>

          {error && <p className="mb-3 text-sm text-destructive">{error}</p>}

          <Button type="submit" disabled={submitting} className="w-full px-3">
            {submitting ? "Signing in…" : "Sign in"}
          </Button>

          {usingDefault && (
            <p className="mt-4 text-center text-xs text-muted-foreground">
              Default credentials are <code>admin</code> / <code>argus</code>. Change them in Settings.
            </p>
          )}
      </form>
    </Card>
  );

  if (phase === "login") {
    // Session expired mid-use: keep the app mounted behind a modal so nothing
    // in progress is lost. First-load login still replaces the screen.
    if (wasAuthed.current) {
      return (
        <>
          {children}
          <div className="fixed inset-0 z-[60] flex items-center justify-center bg-black/60 p-6">
            {loginForm}
          </div>
        </>
      );
    }
    return (
      <div className="flex h-screen w-full items-center justify-center p-6">
        {loginForm}
      </div>
    );
  }

  return <>{children}</>;
}
