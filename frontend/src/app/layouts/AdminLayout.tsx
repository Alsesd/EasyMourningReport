import { useEffect, useState } from "react";
import { Outlet, NavLink, useLocation, useSearchParams } from "react-router-dom";
import { useAuth } from "@/platform/auth/AuthContext";
import { ThemeToggle } from "@/ui/ThemeToggle";
import { BrandMark } from "@/ui/BrandMark";
import { BrandLogo } from "@/ui/BrandLogo";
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
      <header className={cn(desktop && "brand-surface", "sticky top-[var(--app-top)] z-40 flex h-[60px] items-center justify-between gap-2 border-b border-border max-lg:bg-surface px-3 print:hidden lg:h-[var(--app-height)] lg:w-[clamp(240px,17rem,30vw)] lg:shrink-0 lg:flex-col lg:items-stretch lg:border-b-0 lg:border-r lg:px-0")}>
        <div className="min-w-0 lg:px-6 lg:py-7">
          <BrandLogo
            to={landing}
            logo={<BrandMark className="h-8 w-8 shrink-0 lg:h-10 lg:w-10" />}
            slotClassName="h-11 w-11"
            className="flex min-h-[44px] min-w-0 items-center gap-1 rounded-control focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary lg:gap-2"
          >
            <span className="block min-w-0 max-[359px]:sr-only">
              <span className="block truncate text-[0.9375rem] font-extrabold leading-tight tracking-tight sm:text-lg lg:text-xl">{uk.productName}</span>
              <span className="mt-1 hidden text-xs leading-snug text-text-muted lg:block">{uk.appSubtitle}</span>
            </span>
          </BrandLogo>
        </div>

        {(desktop || !navHidden) && items.length > 0 && (
          <nav
            aria-label={uk.nav.portalLabel}
            className="fixed inset-x-0 bottom-0 flex h-[var(--bottom-nav-height)] border-t border-border bg-surface px-1 pb-[env(safe-area-inset-bottom)] lg:static lg:block lg:h-auto lg:flex-1 lg:space-y-1.5 lg:overflow-y-auto lg:border-0 lg:bg-transparent lg:px-4 lg:pb-2"
          >
            {(desktop ? items : homeFirst(items, landing)).map((item) => (
              <div key={item.id} className="min-w-[44px] flex-auto lg:min-w-0">
                <NavLink
                  to={item.keepPeriod && period ? { pathname: item.to, search: new URLSearchParams({ period }).toString() } : item.to}
                  title={item.label}
                  className={cn(
                    "flex h-full min-h-[44px] flex-col items-center justify-center gap-1 px-0.5 text-[clamp(10px,3.15vw,0.8125rem)] font-medium transition-colors lg:h-auto lg:min-h-[48px] lg:flex-row lg:justify-start lg:gap-3 lg:rounded-control lg:px-3 lg:text-[0.9375rem]",
                    item === active
                      ? "font-bold text-primary lg:bg-primary lg:text-primary-fg"
                      : "text-text-muted hover:bg-surface-raised hover:text-text-main lg:hover:bg-surface",
                  )}
                >
                  <span className={cn("grid h-7 w-11 shrink-0 place-items-center rounded-full lg:h-auto lg:w-auto", item === active && "bg-primary-soft lg:bg-transparent")}>
                    <item.icon className="h-5 w-5" strokeWidth={item === active ? 2.1 : 1.8} aria-hidden="true" />
                  </span>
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
          <div className="min-w-0 sm:max-w-[28vw] lg:order-first lg:w-full lg:max-w-none">
            <AccountMenu variant={desktop ? "sidebar" : "header"} />
          </div>
        </div>
      </header>

      <main
        id="workspace"
        tabIndex={-1}
        className={cn(
          "min-w-0 flex-1 px-4 pt-5 focus:outline-none print:!p-0 sm:px-8 lg:px-10 lg:pt-8",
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
