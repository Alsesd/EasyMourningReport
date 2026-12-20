import { useEffect, useState } from "react";
import { Outlet, NavLink, useLocation, useSearchParams } from "react-router-dom";
import { useAuth } from "@/platform/auth/AuthContext";
import { ThemeToggle } from "@/ui/ThemeToggle";
import { MakerMark } from "@/ui/MakerMark";
import { useMediaQuery } from "@/ui/useMediaQuery";
import { ukPlatform as uk } from "@/platform/i18n";
import { navFor } from "@/app/registry";
import { homeFirst, useLandingPath } from "@/app/routing/landing";
import { AccountMenu } from "@/platform/account/AccountMenu";
import { NotificationBell } from "@/platform/notifications/NotificationBell";
import { HubRailNav } from "@/platform/admin/HubNav";
import { HUB_PATH, sectionPath } from "@/platform/admin/sections";
import { adminSectionsFor, useModuleRegistry } from "@/platform/modules";
import { BottomNavControl } from "@/platform/shell/bottomNav";
import { cn } from "@/ui/utils";

export default function AdminLayout() {
  const { session } = useAuth();
  const { pathname } = useLocation();
  const [searchParams] = useSearchParams();
  const period = searchParams.get("period");
  const desktop = useMediaQuery("(min-width: 1024px)");
  const [navHidden, setNavHidden] = useState(false);
  const sections = adminSectionsFor(useModuleRegistry(), session?.permissions);
  const items = navFor(session?.permissions);
  const landing = useLandingPath();
  const active = items.find(({ to }) => pathname === to || pathname.startsWith(`${to}/`));
  const section = sections.find(({ id }) => sectionPath(id) === pathname);
  const pageTitle = section?.label ?? active?.label ?? uk.appTitle;

  useEffect(() => {
    document.title = `${pageTitle} — ${uk.appTitle}`;
  }, [pageTitle]);

  // Keep one set of controls mounted across breakpoints. The bell also delivers device notifications.
  return (
    <div className="flex min-h-[var(--app-height)] flex-col text-text-main lg:flex-row">
      <a href="#workspace" className="sr-only focus:not-sr-only focus:fixed focus:left-2 focus:top-[var(--app-top)] focus:z-50 focus:bg-surface focus:p-3">
        {uk.nav.skipToContent}
      </a>
      <header className="sticky top-[var(--app-top)] z-40 flex h-[60px] items-center justify-between gap-2 border-b border-border bg-page px-3 print:hidden lg:h-[var(--app-height)] lg:w-[clamp(240px,17rem,30vw)] lg:shrink-0 lg:flex-col lg:items-stretch lg:border-b-0 lg:border-r lg:bg-surface-raised lg:px-0">
        <div className="flex min-w-0 items-center gap-2 lg:gap-3 lg:px-5 lg:py-5">
          <span aria-hidden="true" className="grid h-8 w-8 shrink-0 place-items-center rounded-control bg-primary font-serif text-sm font-semibold text-primary-fg lg:h-9 lg:w-9">
            ЛЗ
          </span>
          <div className="min-w-0">
            <p className="font-serif text-sm font-semibold leading-tight sm:text-base lg:text-[1.0625rem]">{desktop ? uk.appTitle : uk.productName}</p>
            <p className="hidden text-xs leading-snug text-text-muted lg:block">{uk.appSubtitle}</p>
          </div>
        </div>

        {(desktop || !navHidden) && items.length > 0 && (
          <nav
            aria-label={uk.nav.portalLabel}
            className="fixed inset-x-0 bottom-0 flex h-[var(--bottom-nav-height)] border-t border-border bg-surface px-1 pb-[env(safe-area-inset-bottom)] lg:static lg:block lg:h-auto lg:flex-1 lg:space-y-0.5 lg:overflow-y-auto lg:border-0 lg:bg-transparent lg:px-3 lg:pb-2"
          >
            {(desktop ? items : homeFirst(items, landing)).map((item) => (
              <div key={item.id} className="min-w-[44px] flex-auto lg:min-w-0">
                <NavLink
                  to={item.keepPeriod && period ? { pathname: item.to, search: new URLSearchParams({ period }).toString() } : item.to}
                  title={item.label}
                  className={cn(
                    "flex h-full min-h-[44px] flex-col items-center justify-center gap-1 px-0.5 text-[clamp(11px,3.5vw,0.8125rem)] transition-colors lg:h-auto lg:flex-row lg:justify-start lg:gap-3 lg:rounded-control lg:px-3 lg:text-[0.9375rem]",
                    item === active
                      ? "bg-primary-soft font-semibold text-primary shadow-[inset_0_3px_0_var(--primary)] lg:shadow-[inset_3px_0_0_var(--primary)]"
                      : "text-text-muted hover:bg-surface-raised hover:text-text-main lg:hover:bg-surface",
                  )}
                >
                  <item.icon className="h-[20px] w-[20px] shrink-0" strokeWidth={1.8} aria-hidden="true" />
                  <span className="max-w-full truncate lg:whitespace-normal lg:[overflow-wrap:anywhere]">
                    {desktop ? item.label : item.shortLabel ?? item.label}
                  </span>
                </NavLink>
                {desktop && item.to === HUB_PATH && item === active && sections.length > 0 && <HubRailNav sections={sections} />}
              </div>
            ))}
          </nav>
        )}

        <div className="flex min-w-0 shrink-0 items-center gap-1 lg:mt-auto lg:flex-wrap lg:border-t lg:border-border lg:px-3 lg:py-3">
          <ThemeToggle placement={desktop ? "up" : "down"} showLabel={false} />
          <NotificationBell className="h-[44px] w-[44px]" />
          <MakerMark above={desktop} className="lg:ml-auto" />
          <div className="min-w-0 sm:max-w-[28vw] lg:order-first lg:w-full lg:max-w-none">
            <AccountMenu variant={desktop ? "sidebar" : "header"} />
          </div>
        </div>
      </header>

      <main
        id="workspace"
        tabIndex={-1}
        className={cn(
          "min-w-0 flex-1 px-4 pt-5 focus:outline-none print:!p-0 sm:px-8 lg:px-10 lg:pt-10",
          !desktop && !navHidden && items.length ? "pb-[calc(var(--bottom-nav-height)+2rem)]" : "pb-12",
        )}
      >
        <BottomNavControl.Provider value={setNavHidden}>
          <Outlet />
        </BottomNavControl.Provider>
      </main>
    </div>
  );
}
