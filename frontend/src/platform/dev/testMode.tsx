/**
 * The dev's test mode (dev branch only): the server runs on a test database, so anyone may sign in as any user
 * without a password. /healthz says so (test_data), and only then the sign-in page lists the users.
 */

import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { LogIn } from "lucide-react";
import { api, ApiError } from "@/platform/api/client";
import { DEV } from "./dev";

export function useTestMode(): boolean {
  const q = useQuery({
    queryKey: ["dev", "test-mode"],
    enabled: DEV,
    staleTime: Infinity,
    queryFn: async () => {
      const r = await fetch("/healthz");
      if (!r.ok) return false;
      const b = (await r.json()) as { test_data?: string };
      return b.test_data === "1";
    },
  });
  return DEV && q.data === true;
}

interface TestUser {
  login: string;
  full_name: string;
  division: string;
  roles: string;
}

/** One tap signs in as a test user (test mode only). */
export function TestSignIn() {
  const on = useTestMode();
  const users = useQuery({
    queryKey: ["dev", "test-users"],
    enabled: on,
    queryFn: () => api.get<TestUser[]>("/api/v1/auth/test-users"),
  });
  const [error, setError] = useState("");
  const [busy, setBusy] = useState("");
  if (!on) return null;
  const enter = async (login: string) => {
    setBusy(login);
    setError("");
    try {
      await api.post("/api/v1/auth/test-login", { login });
      window.location.assign("/");
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "Не вдалося увійти");
      setBusy("");
    }
  };
  return (
    <section aria-labelledby="test-sign-in" className="mt-6 rounded-card border-2 border-dashed border-primary/50 p-3">
      <h3 id="test-sign-in" className="text-sm font-semibold text-text-main">
        Тестовий вхід — без пароля
      </h3>
      <p className="mt-0.5 text-xs text-text-muted">Тут лише тестові дані. Оберіть, ким увійти.</p>
      {error && (
        <p role="alert" className="mt-2 text-sm text-destructive">
          {error}
        </p>
      )}
      <ul className="mt-2 grid min-w-0 gap-1.5">
        {(users.data ?? []).map((u) => (
          <li key={u.login} className="min-w-0">
            <button
              type="button"
              onClick={() => void enter(u.login)}
              disabled={Boolean(busy)}
              className="flex min-h-[48px] w-full min-w-0 items-center gap-3 overflow-hidden rounded-control border border-border bg-surface px-3 py-2 text-left hover:border-primary focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-primary disabled:opacity-60"
            >
              <LogIn className="h-4 w-4 shrink-0 text-primary" aria-hidden="true" />
              <span className="min-w-0 flex-1">
                <span className="block truncate text-sm font-medium text-text-main">
                  {u.full_name || u.login} <span className="font-mono text-xs text-text-muted">{u.login}</span>
                </span>
                <span className="block truncate text-xs text-text-muted">{[u.division, u.roles].filter(Boolean).join(" · ") || "—"}</span>
              </span>
            </button>
          </li>
        ))}
      </ul>
    </section>
  );
}
