import { BusinessDayProvider } from "@/platform/businessDay";
import { dropPushSubscription } from "@/platform/device/push";
import React, { createContext, useCallback, useContext, useEffect } from "react";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { api, ApiError } from "@/platform/api/client";
import { passkeyApi, type PasskeyLoginOptions } from "@/platform/auth/passkeys";
import { suppressAutoBiometric } from "@/platform/auth/biometricPref";
import { SESSION_KEY } from "@/platform/auth/queryClient";
import type { SessionDTO, LoginDTO, MessageDTO } from "@/platform/api/types";

interface AuthContextType {
  session: SessionDTO | null;
  isLoading: boolean;
  /**
   * The session could not be read (network down, 5xx, the request paused offline) and nothing is known yet.
   * Not the same as signed out (a 401): the routes show a retry instead of sending the person to /login.
   */
  connectionError: boolean;
  isAuthenticated: boolean;
  login: (credentials: LoginDTO) => Promise<SessionDTO>;
  /** Biometric sign-in with a registered passkey. */
  loginWithPasskey: (opts?: PasskeyLoginOptions) => Promise<SessionDTO>;
  logout: () => Promise<void>;
  refetchSession: () => Promise<void>;
  /** True when the signed-in user holds at least one of the permission codes. */
  can: (...codes: string[]) => boolean;
}

const AuthContext = createContext<AuthContextType | undefined>(undefined);

export function AuthProvider({ children }: { children: React.ReactNode }) {
  const queryClient = useQueryClient();

  const {
    data: session,
    isLoading,
    isError,
    fetchStatus,
    refetch,
  } = useQuery<SessionDTO | null>({
    queryKey: SESSION_KEY,
    queryFn: async () => {
      try {
        return await api.get<SessionDTO>("/api/v1/session");
      } catch (err) {
        if (err instanceof ApiError && err.status === 401) {
          return null;
        }
        throw err;
      }
    },
    retry: (failureCount, error) => {
      if (error instanceof ApiError && error.status === 401) {
        return false;
      }
      return failureCount < 2;
    },
    staleTime: 5 * 60 * 1000,
  });
  const connectionError = session === undefined && (isError || fetchStatus === "paused");

  // A tab coming back into view re-checks the session, so one that ended meanwhile (or expired) is noticed
  // before the next action fails.
  useEffect(() => {
    const onVisible = () => {
      if (document.visibilityState === "visible") void queryClient.invalidateQueries({ queryKey: SESSION_KEY });
    };
    document.addEventListener("visibilitychange", onVisible);
    return () => document.removeEventListener("visibilitychange", onVisible);
  }, [queryClient]);

  const setSession = (newSession: SessionDTO) => queryClient.setQueryData(SESSION_KEY, newSession);

  const loginMutation = useMutation({
    mutationFn: (credentials: LoginDTO) => api.post<SessionDTO>("/api/v1/auth/login", credentials),
    onSuccess: setSession,
  });

  const passkeyMutation = useMutation({
    mutationFn: (opts?: PasskeyLoginOptions) => passkeyApi.login(opts),
    onSuccess: setSession,
  });

  const logoutMutation = useMutation({
    mutationFn: async () => {
      // This browser must stop receiving the signed-in person's messages before the session ends.
      await dropPushSubscription().catch(() => undefined);
      try {
        await api.post<MessageDTO>("/api/v1/auth/logout");
      } catch {
        // Fallback: even if network error, clear local state
      }
    },
    onSuccess: () => {
      suppressAutoBiometric();
      queryClient.setQueryData(SESSION_KEY, null);
      queryClient.clear();
    },
  });

  const login = (credentials: LoginDTO) => loginMutation.mutateAsync(credentials);
  const loginWithPasskey = (opts?: PasskeyLoginOptions) => passkeyMutation.mutateAsync(opts);

  const logout = async () => {
    await logoutMutation.mutateAsync();
  };

  const refetchSession = useCallback(async () => {
    await refetch();
  }, [refetch]);

  const can = (...codes: string[]) =>
    Boolean(session && codes.some((code) => session.permissions?.includes(code)));

  return (
    <AuthContext.Provider
      value={{
        session: session ?? null,
        isLoading,
        connectionError,
        isAuthenticated: Boolean(session),
        login,
        loginWithPasskey,
        logout,
        refetchSession,
        can,
      }}
    >
      <BusinessDayProvider timeZone={session?.time_zone}>{children}</BusinessDayProvider>
    </AuthContext.Provider>
  );
}

export function useAuth() {
  const ctx = useContext(AuthContext);
  if (!ctx) {
    throw new Error("useAuth must be used within an AuthProvider");
  }
  return ctx;
}
