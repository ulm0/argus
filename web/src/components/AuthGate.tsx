"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import * as api from "@/lib/api";
import { UNAUTHORIZED_EVENT } from "@/lib/api";
import { Button } from "@/components/ui/button";
import { Eye, CircleAlert } from "lucide-react";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Card } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";

// setup: login is on and nobody set a password yet. broken: config.yaml has an error.
type Phase = "loading" | "authed" | "login" | "setup" | "broken";

export default function AuthGate({ children }: { children: React.ReactNode }) {
  const [phase, setPhase] = useState<Phase>("loading");
  const [usingDefault, setUsingDefault] = useState(false);
  // Once the app has rendered, a mid-session 401 shows the form as an overlay
  // instead of unmounting the app — otherwise an expiring session silently
  // discards whatever the user was half-way through typing.
  const wasAuthed = useRef(false);

  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [repeat, setRepeat] = useState("");
  const [configError, setConfigError] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    let cancelled = false;
    api
      .getAuthStatus()
      .then((s) => {
        if (cancelled) return;
        setUsingDefault(s.using_default);
        if (s.config_error) {
          setConfigError(s.config_error);
          setPhase("broken");
          return;
        }
        if (s.needs_password) setUsername("admin");
        setPhase(s.needs_password ? "setup" : !s.enabled || s.authenticated ? "authed" : "login");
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
      if (phase === "setup" && password !== repeat) {
        setError("The two passwords are not the same");
        return;
      }
      setSubmitting(true);
      setError(null);
      try {
        const res = await (phase === "setup" ? api.setupPassword : api.login)(username, password);
        setUsingDefault(res.using_default);
        setPassword("");
        setRepeat("");
        setPhase("authed");
      } catch (e) {
        setError(
          e instanceof api.ApiError && e.status === 401
            ? "Invalid username or password"
            : e instanceof api.ApiError && phase === "setup"
              ? e.message
            : "Couldn't reach the device — check your Wi-Fi connection",
        );
      } finally {
        setSubmitting(false);
      }
    },
    [phase, username, password, repeat],
  );

  if (phase === "loading") {
    return (
      <div className="flex h-screen w-full items-center justify-center text-muted-foreground">
        Loading…
      </div>
    );
  }

  if (phase === "broken") {
    return (
      <div data-section="home" className="flex h-dvh w-full items-center justify-center bg-section p-6">
        <Card className="w-full max-w-md gap-4 p-6">
          <h1 className="text-2xl font-extrabold tracking-[-0.01em]">Argus cannot read config.yaml</h1>
          <Alert variant="destructive">
            <CircleAlert />
            <AlertDescription>{configError}</AlertDescription>
          </Alert>
          <p className="text-[15px] text-foreground">
            Correct the file, then start Argus again. On a card, it is config.yaml on the ARGUSBOOT volume.
          </p>
          <p className="text-sm text-muted-foreground">Until then the car keeps its drives, and nothing else works.</p>
        </Card>
      </div>
    );
  }

  const setup = phase === "setup";
  const loginForm = (
    <Card data-section="home" className="w-full max-w-sm gap-0 overflow-hidden p-0">
      <div className="flex items-center gap-2.5 bg-section px-6 pt-6 pb-5 text-section-foreground">
        <Eye className="size-6" aria-hidden />
        <div>
          <h1 className="text-2xl font-extrabold tracking-[-0.01em]">Argus</h1>
          <p className="text-sm font-medium text-section-muted">{setup ? "Choose your password" : "Sign in to continue"}</p>
        </div>
      </div>
      <form onSubmit={onSubmit} className="space-y-4 p-6">
        <div className="space-y-1.5">
          <Label htmlFor="auth-username">Username</Label>
          <Input
            id="auth-username"
            type="text"
            autoComplete="username"
            value={username}
            onChange={(e) => setUsername(e.target.value)}
            autoFocus
          />
        </div>

        <div className="space-y-1.5">
          <Label htmlFor="auth-password">Password</Label>
          <Input
            id="auth-password"
            type="password"
            autoComplete={setup ? "new-password" : "current-password"}
            value={password}
            onChange={(e) => setPassword(e.target.value)}
          />
          {setup && <p className="text-sm text-muted-foreground">At least 8 characters.</p>}
        </div>

        {setup && (
          <div className="space-y-1.5">
            <Label htmlFor="auth-repeat">Password again</Label>
            <Input
              id="auth-repeat"
              type="password"
              autoComplete="new-password"
              value={repeat}
              onChange={(e) => setRepeat(e.target.value)}
            />
          </div>
        )}

        {error && (
          <Alert variant="destructive">
            <CircleAlert />
            <AlertDescription>{error}</AlertDescription>
          </Alert>
        )}

        <Button type="submit" size="lg" disabled={submitting} className="w-full">
          {setup ? (submitting ? "Saving…" : "Save and continue") : submitting ? "Signing in…" : "Sign in"}
        </Button>

        {usingDefault && (
          <p className="text-center text-sm text-muted-foreground">
            Default credentials are <code>admin</code> / <code>argus</code>. Change them in Settings.
          </p>
        )}
      </form>
    </Card>
  );

  if (phase === "login" || phase === "setup") {
    // Session expired mid-use: keep the app mounted behind a modal so nothing
    // in progress is lost. First-load login still replaces the screen.
    if (wasAuthed.current) {
      return (
        <>
          {children}
          <div className="fixed inset-0 z-[60] flex items-center justify-center bg-foreground/50 p-6">
            {loginForm}
          </div>
        </>
      );
    }
    return (
      <div data-section="home" className="flex h-dvh w-full items-center justify-center bg-section p-6">
        {loginForm}
      </div>
    );
  }

  return <>{children}</>;
}
