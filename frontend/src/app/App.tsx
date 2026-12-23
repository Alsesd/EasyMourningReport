import { DevBar } from "@/platform/dev/DevBar";
import { BiometricOffer } from "@/platform/account/BiometricOffer";
import { DeviceSetup } from "@/platform/device/DeviceSetup";
import { Suspense, lazy } from "react";
import { BrowserRouter, Routes, Route, Navigate } from "react-router-dom";
import { QueryClientProvider } from "@tanstack/react-query";
import { ThemeProvider } from "@/platform/theme/ThemeContext";
import { AuthProvider, useAuth } from "@/platform/auth/AuthContext";
import { createAppQueryClient } from "@/platform/auth/queryClient";
import { ModuleRegistryContext, type ModuleRoute } from "@/platform/modules";
import { PageSpinner, ProtectedRoute, SessionUnavailable } from "@/app/routing/ProtectedRoute";
import { useLandingPath } from "@/app/routing/landing";
import { NotFoundPage } from "@/app/pages/NotFoundPage";
import { LoginPage } from "@/app/pages/LoginPage";
import { appModules } from "@/app/registry";

const AdminLayout = lazy(() => import("@/app/layouts/AdminLayout"));

const queryClient = createAppQueryClient();

function RootRedirect() {
  const { session, isLoading, connectionError } = useAuth();
  const landing = useLandingPath();
  if (isLoading) return <PageSpinner />;
  if (connectionError) return <SessionUnavailable />;
  if (!session) return <Navigate to="/login" replace />;
  return <Navigate to={landing} replace />;
}

const routes = appModules.flatMap((m) => m.routes);
const standaloneRoutes = routes.filter((r) => r.layout === "standalone");
// Shell routes live under /admin, except those a module gives an absolute path (the store report keeps /report):
// they get the same layout through a pathless route.
const shellRoutes = routes.filter((r) => r.layout !== "standalone" && !r.path.startsWith("/"));
const rootShellRoutes = routes.filter((r) => r.layout !== "standalone" && r.path.startsWith("/"));

function pageRoute({ path, component: Page, permissions }: ModuleRoute) {
  return (
    <Route
      key={path}
      path={path}
      element={
        <ProtectedRoute permissions={permissions}>
          <Page />
        </ProtectedRoute>
      }
    />
  );
}

const shellLayout = (
  <ProtectedRoute>
    <AdminLayout />
  </ProtectedRoute>
);

function PersonalTheme({ children }: { children: React.ReactNode }) {
  const { session } = useAuth();
  return <ThemeProvider userId={session?.user_id}>{children}</ThemeProvider>;
}

export function App() {
  return (
    <QueryClientProvider client={queryClient}>
      <DevBar />
      <AuthProvider>
        <PersonalTheme>
          <ModuleRegistryContext.Provider value={appModules}>
            <BrowserRouter>
              <BiometricOffer />
              <DeviceSetup />
              <Suspense fallback={<PageSpinner />}>
                <Routes>
                  <Route path="/login" element={<LoginPage />} />
                  {standaloneRoutes.map(pageRoute)}
                  <Route element={shellLayout}>{rootShellRoutes.map(pageRoute)}</Route>
                  <Route path="/admin" element={shellLayout}>
                    <Route index element={<RootRedirect />} />
                    {shellRoutes.map(pageRoute)}
                    <Route path="*" element={<NotFoundPage />} />
                  </Route>
                  <Route path="/" element={<RootRedirect />} />
                  <Route path="*" element={<NotFoundPage />} />
                </Routes>
              </Suspense>
            </BrowserRouter>
          </ModuleRegistryContext.Provider>
        </PersonalTheme>
      </AuthProvider>
    </QueryClientProvider>
  );
}
