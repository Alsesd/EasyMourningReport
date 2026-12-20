import React, { useEffect, useRef, useState } from "react";
import { Navigate, useLocation, useNavigate } from "react-router-dom";
import { useAuth } from "@/platform/auth/AuthContext";
import { ukPlatform as uk } from "@/platform/i18n";
import { landingPathFor } from "@/app/routing/landing";
import { BrandMark } from "@/ui/BrandMark";
import { Input } from "@/ui/Input";
import { Button } from "@/ui/Button";
import { ThemeToggle } from "@/ui/ThemeToggle";
import { BrandLogo } from "@/ui/BrandLogo";
import { ApiError } from "@/platform/api/client";
import type { SessionDTO } from "@/platform/api/types";
import { conditionalMediationAvailable, passkeysSupported } from "@/platform/auth/passkeys";
import { biometricChoice, clearSuppressAutoBiometric, markFreshPasswordLogin, setBiometricChoice, takeSuppressAutoBiometric } from "@/platform/auth/biometricPref";
import { AlertCircle, ArrowRight, Eye, EyeOff, Fingerprint, ShieldCheck } from "lucide-react";
import { returnPath } from "./returnPath";
import { TestSignIn } from "@/platform/dev/testMode";

export function LoginPage() {
  const { session, isLoading, login, loginWithPasskey } = useAuth();
  const navigate = useNavigate();
  const location = useLocation();
  // Deep links survive sign-in; the route guard sends the user on if they may not open the page.
  const target = (s: SessionDTO) => returnPath(location.state) ?? landingPathFor(s);

  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [showPassword, setShowPassword] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [pending, setPending] = useState<"password" | "passkey" | null>(null);
  const isSubmitting = pending !== null;
  const usernameRef = useRef<HTMLInputElement>(null);
  const passwordRef = useRef<HTMLInputElement>(null);
  const missingCredentials = error === uk.auth.credentialsRequired;

  const passkeyAbort = useRef<AbortController | null>(null);
  const abortPasskey = () => {
    passkeyAbort.current?.abort();
    passkeyAbort.current = null;
  };
  const signedInWithPasskey = (newSession: SessionDTO) => {
    setBiometricChoice("on");
    navigate(target(newSession), { replace: true });
  };
  // A refusal or a closed prompt is not an error worth showing when the page tried by itself.
  const isDismissed = (err: unknown) => err instanceof DOMException && (err.name === "NotAllowedError" || err.name === "AbortError");

  const handlePasskey = async () => {
    abortPasskey();
    setError(null);
    setPending("passkey");
    try {
      signedInWithPasskey(await loginWithPasskey());
    } catch (err) {
      if (err instanceof ApiError) setError(err.message);
      else if (isDismissed(err)) setError(uk.auth.passkeyCancelled);
      else setError(uk.auth.networkError);
      void armConditional();
    } finally {
      setPending(null);
    }
  };

  /** Waits quietly for a pick from the browser's autofill list on the login field (no modal, no tap needed first). */
  const armConditional = async () => {
    abortPasskey();
    const ac = new AbortController();
    passkeyAbort.current = ac;
    if (!(await conditionalMediationAvailable()) || ac.signal.aborted) return;
    try {
      signedInWithPasskey(await loginWithPasskey({ conditional: true, signal: ac.signal }));
    } catch (err) {
      if (err instanceof ApiError && !ac.signal.aborted) setError(err.message);
    }
  };

  // A device that agreed to biometric sign-in offers it by itself (a modal prompt, which Chromium allows without a tap),
  // except right after a sign-out. Whenever the browser supports it, the passkey is also offered in the login field's
  // autofill list, which needs no tap either and is the only route where browsers (Safari) refuse an unprompted modal.
  const autoTried = useRef(false);
  const suppressed = useRef<boolean | null>(null);
  useEffect(() => {
    if (isLoading || session || autoTried.current || !passkeysSupported()) return;
    autoTried.current = true;
    if (suppressed.current === null) suppressed.current = takeSuppressAutoBiometric();
    const ac = new AbortController();
    passkeyAbort.current = ac;
    void (async () => {
      if (biometricChoice() === "on" && !suppressed.current) {
        try {
          signedInWithPasskey(await loginWithPasskey({ signal: ac.signal }));
          return;
        } catch (err) {
          if (ac.signal.aborted) return;
          if (err instanceof ApiError) setError(err.message);
          else if (!isDismissed(err)) setError(uk.auth.networkError);
        }
      }
      if (!ac.signal.aborted) await armConditional();
    })();
    return () => {
      // StrictMode runs effects twice; the second run must start over.
      autoTried.current = false;
      ac.abort();
      abortPasskey();
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [isLoading, session]);

  useEffect(() => {
    document.title = `${uk.auth.loginTitle} — ${uk.appTitle}`;
  }, []);

  if (isLoading) {
    return (
      <div className="min-h-[var(--app-height)] flex items-center justify-center bg-page text-text-muted" role="status" aria-live="polite">
        <div className="mr-3 h-5 w-5 animate-spin rounded-full border-2 border-primary border-t-transparent" />
        {uk.common.loading}
      </div>
    );
  }

  if (session) {
    return <Navigate to={target(session)} replace />;
  }

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    abortPasskey();
    clearSuppressAutoBiometric();
    if (!username.trim() || !password) {
      setError(uk.auth.credentialsRequired);
      (!username.trim() ? usernameRef : passwordRef).current?.focus();
      void armConditional();
      return;
    }

    setError(null);
    setPending("password");

    try {
      const newSession = await login({ login: username.trim(), password });
      markFreshPasswordLogin();
      navigate(target(newSession), { replace: true });
    } catch (err) {
      // The API client gives Ukrainian text for every failure; anything else gets the shared network message.
      setError(err instanceof ApiError ? err.message : uk.auth.networkError);
      void armConditional();
    } finally {
      setPending(null);
    }
  };

  return (
    <div className="min-h-[var(--app-height)] bg-surface lg:grid lg:grid-cols-[0.95fr_1.05fr]">
      <aside className="brand-surface relative flex flex-col lg:overflow-hidden px-5 py-3 sm:px-10 sm:py-6 lg:px-[clamp(40px,6vw,96px)] lg:py-12">
        <div className="flex items-center justify-between gap-3">
          <BrandLogo
            logo={<BrandMark className="h-9 w-9 shrink-0 lg:h-14 lg:w-14" />}
            slotClassName="h-11 w-11 lg:h-14 lg:w-14"
            className="flex min-w-0 items-center gap-2 lg:flex-col lg:items-start lg:gap-8"
          >
            <h1 className="text-lg leading-tight lg:text-[clamp(3rem,4.5vw,5rem)]">{uk.productName}</h1>
          </BrandLogo>
          <div className="flex items-center gap-1 lg:hidden">
            <ThemeToggle />
          </div>
        </div>
        <p className="mt-4 hidden max-w-sm text-lg leading-relaxed text-text-muted lg:block">{uk.auth.portalDescription}</p>
        <svg aria-hidden="true" viewBox="0 0 640 360" preserveAspectRatio="xMidYMid slice" className="my-6 hidden min-h-64 w-full flex-1 overflow-visible lg:block">
          {Array.from({ length: 22 }, (_, i) => (
            <path
              key={i}
              d={`M -130 ${105 + i * 10} C 60 ${-140 + i * 18} 185 ${410 - i * 12} 325 ${216 + i * 6} S 550 ${-100 + i * 17} 780 ${75 + i * 4}`}
              fill="none"
              stroke="currentColor"
              strokeWidth="1.6"
              className="text-primary"
              opacity={0.9 - i * 0.035}
            />
          ))}
        </svg>
        <p className="hidden text-xs text-text-muted lg:block">© {new Date().getFullYear()} {uk.productName}</p>
      </aside>

      <section className="flex flex-col px-5 py-9 sm:px-10 sm:py-12 lg:px-[clamp(40px,7vw,112px)] lg:py-6">
        <div className="hidden items-center justify-end gap-2 lg:flex">
          <ThemeToggle />
        </div>

        <main className="flex flex-1 items-center justify-center">
          <div className="min-w-0 w-full max-w-[400px]">
            <h2 className="text-[1.875rem] leading-tight sm:text-[2.125rem] text-text-main">{uk.auth.loginTitle}</h2>
            <p className="mt-1.5 text-[0.9375rem] text-text-muted">{uk.auth.loginDescription}</p>

            <TestSignIn />

            <form onSubmit={handleSubmit} className="mt-5 space-y-4 sm:mt-8 sm:space-y-5" noValidate>
              {error && (
                <div id="login-error" role="alert" className="flex items-start gap-2.5 border-l-2 border-destructive bg-destructive/10 px-3.5 py-3 text-sm text-destructive">
                  <AlertCircle className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
                  <span>{error}</span>
                </div>
              )}

              <div className="space-y-1.5">
                <label htmlFor="login-username" className="block text-sm font-semibold text-text-main">
                  {uk.auth.loginLabel}
                </label>
                <Input
                  ref={usernameRef}
                  id="login-username"
                  name="username"
                  type="text"
                  autoComplete="username webauthn"
                  autoCapitalize="none"
                  spellCheck={false}
                  required
                  value={username}
                  onChange={(e) => {
                    setUsername(e.target.value);
                    setError(null);
                  }}
                  placeholder={uk.auth.loginPlaceholder}
                  disabled={isSubmitting}
                  aria-invalid={(missingCredentials && !username.trim()) || undefined}
                  aria-describedby={error ? "login-error" : undefined}
                  className="min-h-[48px]"
                />
              </div>

              <div className="space-y-1.5">
                <label htmlFor="login-password" className="block text-sm font-semibold text-text-main">
                  {uk.auth.passwordLabel}
                </label>
                <div className="relative">
                  <Input
                    ref={passwordRef}
                    id="login-password"
                    name="password"
                    type={showPassword ? "text" : "password"}
                    autoComplete="current-password"
                    required
                    value={password}
                    onChange={(e) => {
                      setPassword(e.target.value);
                      setError(null);
                    }}
                    disabled={isSubmitting}
                    aria-invalid={(missingCredentials && !password) || undefined}
                    aria-describedby={error ? "login-error" : undefined}
                    className="min-h-[48px] pr-12"
                  />
                  <button
                    type="button"
                    className="absolute right-0.5 top-1/2 grid h-11 w-11 -translate-y-1/2 place-items-center rounded-control text-text-muted transition-colors hover:text-text-main disabled:pointer-events-none disabled:opacity-50"
                    onClick={() => setShowPassword((visible) => !visible)}
                    aria-label={showPassword ? uk.auth.hidePassword : uk.auth.showPassword}
                    aria-pressed={showPassword}
                    title={showPassword ? uk.auth.hidePassword : uk.auth.showPassword}
                    disabled={isSubmitting}
                  >
                    {showPassword ? <EyeOff className="h-4 w-4" aria-hidden="true" /> : <Eye className="h-4 w-4" aria-hidden="true" />}
                  </button>
                </div>
              </div>

              <Button type="submit" size="lg" className="w-full" isLoading={pending === "password"} disabled={isSubmitting}>
                {pending === "password" ? uk.auth.submittingButton : uk.auth.submitButton}
                {!isSubmitting && <ArrowRight aria-hidden="true" className="h-5 w-5" />}
              </Button>
            </form>

            {passkeysSupported() && (
              <div className="mt-5">
                <p className="mb-4 flex items-center gap-3 text-sm text-text-muted">
                  <span aria-hidden="true" className="h-px flex-1 bg-border" />
                  {uk.auth.passkeyOr}
                  <span aria-hidden="true" className="h-px flex-1 bg-border" />
                </p>
                <Button type="button" variant="outline" size="lg" className="w-full" onClick={handlePasskey} disabled={isSubmitting}>
                  <Fingerprint className="h-5 w-5 shrink-0" aria-hidden="true" />
                  {pending === "passkey" ? uk.auth.passkeyBusy : uk.auth.passkeyButton}
                </Button>
              </div>
            )}

            <p className="mt-7 flex items-center justify-center gap-2 text-sm text-text-muted">
              <ShieldCheck aria-hidden="true" className="h-4 w-4 shrink-0" />
              {uk.auth.dataPrivacyNote}
            </p>
          </div>
        </main>
      </section>
    </div>
  );
}
