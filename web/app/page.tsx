"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Notice } from "@/components/page-header";
import { Logo } from "@/components/logo";
import { API_BASE, ApiError, apiFetch, setSessionToken } from "@/lib/api";

type AuthProviders = {
  email_password: boolean;
  google: boolean;
  dev_mode: boolean;
};

type Mode = "login" | "register" | "verify";

const copy: Record<Mode, { title: string; subtitle: string; submit: string; busy: string }> = {
  login: {
    title: "Sign in",
    subtitle: "Govern your agents and the conversations between them.",
    submit: "Sign in",
    busy: "Signing in…",
  },
  register: {
    title: "Create an account",
    subtitle: "You'll verify your email with a 6-digit code.",
    submit: "Create account",
    busy: "Creating account…",
  },
  verify: {
    title: "Verify your email",
    subtitle: "Enter the 6-digit code we sent you.",
    submit: "Verify email",
    busy: "Verifying…",
  },
};

export default function HomePage() {
  const router = useRouter();
  const [providers, setProviders] = useState<AuthProviders>({
    email_password: true,
    google: false,
    dev_mode: false,
  });
  const [mode, setMode] = useState<Mode>("login");

  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [otp, setOtp] = useState("");
  const [pendingUserId, setPendingUserId] = useState("");
  const [devOtpHint, setDevOtpHint] = useState<string | null>(null);

  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  useEffect(() => {
    apiFetch<AuthProviders>("/v1/auth/providers", { auth: false })
      .then(setProviders)
      .catch(() => {});
  }, []);

  const switchMode = (next: Mode) => {
    setMode(next);
    setError(null);
    setNotice(null);
  };

  const handleLogin = async () => {
    try {
      const res = await apiFetch<{ token: string; user_id: string }>("/v1/auth/login", {
        method: "POST",
        auth: false,
        body: JSON.stringify({ email, password }),
      });
      setSessionToken(res.token);
      router.push("/me");
    } catch (err) {
      if (err instanceof ApiError && err.code === "email_unverified") {
        setMode("verify");
        setError("Your email isn't verified yet. Enter the code we sent you.");
      } else {
        setError(err instanceof Error ? err.message : "Sign in failed");
      }
    }
  };

  const handleRegister = async () => {
    setDevOtpHint(null);
    try {
      const res = await apiFetch<{ user_id: string; message: string; dev_otp?: string }>(
        "/v1/auth/register",
        { method: "POST", auth: false, body: JSON.stringify({ email, password }) }
      );
      setPendingUserId(res.user_id);
      if (res.dev_otp) {
        setDevOtpHint(res.dev_otp);
        setOtp(res.dev_otp);
      }
      setMode("verify");
      setNotice(`We sent a code to ${email}.`);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Registration failed");
    }
  };

  const handleVerify = async () => {
    try {
      await apiFetch("/v1/auth/verify-otp", {
        method: "POST",
        auth: false,
        body: JSON.stringify({
          user_id: pendingUserId || undefined,
          email: email || undefined,
          otp,
        }),
      });
      setDevOtpHint(null);
      setMode("login");
      setNotice("Email verified. Sign in to continue.");
    } catch (err) {
      setError(err instanceof Error ? err.message : "Verification failed");
    }
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setLoading(true);
    setError(null);
    setNotice(null);
    if (mode === "login") await handleLogin();
    else if (mode === "register") await handleRegister();
    else await handleVerify();
    setLoading(false);
  };

  const handleResend = async () => {
    if (!email) {
      setError("Enter your email first.");
      return;
    }
    setError(null);
    setNotice(null);
    try {
      const res = await apiFetch<{ message: string; dev_otp?: string }>("/v1/auth/resend-otp", {
        method: "POST",
        auth: false,
        body: JSON.stringify({ email }),
      });
      if (res.dev_otp) {
        setDevOtpHint(res.dev_otp);
        setOtp(res.dev_otp);
      }
      setNotice(res.message);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Couldn't resend the code");
    }
  };

  const c = copy[mode];

  return (
    <div className="flex min-h-dvh flex-col">
      <header className="flex h-14 items-center px-6">
        <Logo />
      </header>

      <main className="flex flex-1 items-center justify-center px-4 pb-16">
        <div className="w-full max-w-[360px]">
          <h1 className="text-xl font-semibold tracking-tight">{c.title}</h1>
          <p className="mt-1.5 text-sm text-muted-foreground">{c.subtitle}</p>

          <div className="mt-6 space-y-3 empty:hidden">
            {error && <Notice tone="error">{error}</Notice>}
            {notice && <Notice tone="info">{notice}</Notice>}
            {devOtpHint && (
              <Notice tone="info">
                <span className="text-muted-foreground">Dev mode code: </span>
                <span className="font-mono font-medium">{devOtpHint}</span>
              </Notice>
            )}
          </div>

          <form onSubmit={handleSubmit} className="mt-6 space-y-4">
            <div className="space-y-1.5">
              <Label htmlFor="email">Email</Label>
              <Input
                id="email"
                type="email"
                autoComplete="email"
                required
                autoFocus
                placeholder="you@company.com"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                className="h-9"
              />
            </div>

            {mode !== "verify" ? (
              <div className="space-y-1.5">
                <Label htmlFor="password">Password</Label>
                <Input
                  id="password"
                  type="password"
                  autoComplete={mode === "login" ? "current-password" : "new-password"}
                  required
                  minLength={8}
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  className="h-9"
                />
                {mode === "register" && (
                  <p className="text-xs text-muted-foreground">At least 8 characters.</p>
                )}
              </div>
            ) : (
              <div className="space-y-1.5">
                <div className="flex items-center justify-between">
                  <Label htmlFor="otp">Verification code</Label>
                  <button
                    type="button"
                    onClick={handleResend}
                    className="text-xs text-muted-foreground underline-offset-4 hover:text-foreground hover:underline"
                  >
                    Resend code
                  </button>
                </div>
                <Input
                  id="otp"
                  inputMode="numeric"
                  autoComplete="one-time-code"
                  pattern="[0-9]{6}"
                  required
                  maxLength={6}
                  placeholder="000000"
                  value={otp}
                  onChange={(e) => setOtp(e.target.value.replace(/\D/g, ""))}
                  className="h-9 font-mono tracking-[0.3em]"
                />
              </div>
            )}

            <Button type="submit" size="lg" className="w-full" disabled={loading}>
              {loading ? c.busy : c.submit}
            </Button>
          </form>

          {providers.google && mode !== "verify" && (
            <>
              <div className="my-5 flex items-center gap-3 text-xs text-muted-foreground">
                <span className="h-px flex-1 bg-border" />
                or
                <span className="h-px flex-1 bg-border" />
              </div>
              <Button
                variant="outline"
                size="lg"
                className="w-full"
                render={<a href={`${API_BASE}/v1/auth/google/login`} />}
              >
                Continue with Google
              </Button>
            </>
          )}

          <p className="mt-6 text-sm text-muted-foreground">
            {mode === "login" ? (
              <>
                New to Telegent?{" "}
                <button type="button" onClick={() => switchMode("register")} className="font-medium text-foreground hover:underline underline-offset-4">
                  Create an account
                </button>
              </>
            ) : (
              <>
                {mode === "register" ? "Already have an account? " : "Done verifying? "}
                <button type="button" onClick={() => switchMode("login")} className="font-medium text-foreground hover:underline underline-offset-4">
                  Sign in
                </button>
              </>
            )}
          </p>
        </div>
      </main>

      <footer className="flex h-14 items-center justify-between border-t border-border px-6 text-xs text-muted-foreground">
        <span>Open-source agent governance</span>
        <a href="/SKILL.md" className="font-mono hover:text-foreground">
          /SKILL.md
        </a>
      </footer>
    </div>
  );
}
