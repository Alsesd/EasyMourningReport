import React, { useEffect } from "react";
import { Navigate, useLocation } from "react-router-dom";
import { useAuth } from "@/platform/auth/AuthContext";
import { ukPlatform as uk } from "@/platform/i18n";
import { allowed } from "@/platform/modules";
import { useLandingPath } from "@/app/routing/landing";

interface ProtectedRouteProps {
  children: React.ReactNode;
  /** The user needs at least one of these permission codes; empty or omitted means any signed-in user. */
  permissions?: string[];
}

export function PageSpinner() {
  return (
    <div className="min-h-screen flex items-center justify-center bg-page text-text-muted">
      <div className="flex flex-col items-center space-y-2">
        <div className="h-6 w-6 animate-spin rounded-full border-2 border-primary border-t-transparent" />
        <span className="text-xs">{uk.common.loading}</span>
      </div>
    </div>
  );
}

/**
 * The session could not be checked (no network, the server restarting after an update, a tunnel error): that is not
 * signing out, so the person is not sent to the login form. Retries on its own every few seconds and on demand.
 */
export function SessionUnavailable() {
  const { refetchSession } = useAuth();
  useEffect(() => {
    const id = window.setInterval(() => void refetchSession(), 5000);
    return () => window.clearInterval(id);
  }, [refetchSession]);
  return (
    <div className="flex min-h-screen items-center justify-center bg-page px-6 text-text-main">
      <div role="alert" className="max-w-sm space-y-3 text-center">
        <p className="text-lg font-semibold">{uk.common.connectionLost}</p>
        <p className="text-sm text-text-muted">{uk.common.connectionLostText}</p>
        <button
          type="button"
          onClick={() => void refetchSession()}
          className="min-h-touch rounded-control border border-border bg-surface px-4 text-sm font-medium hover:border-text-muted/50 focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-primary"
        >
          {uk.common.retry}
        </button>
      </div>
    </div>
  );
}

export function ProtectedRoute({ children, permissions = [] }: ProtectedRouteProps) {
  const { session, isLoading, connectionError } = useAuth();
  const location = useLocation();
  const landing = useLandingPath();

  if (isLoading) {
    return <PageSpinner />;
  }

  if (connectionError) {
    return <SessionUnavailable />;
  }

  if (!session) {
    return <Navigate to="/login" state={{ from: location }} replace />;
  }

  if (!allowed(session.permissions, permissions)) {
    return <Navigate to={landing} replace />;
  }

  return <>{children}</>;
}
