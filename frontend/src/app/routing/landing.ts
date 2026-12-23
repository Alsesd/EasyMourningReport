/**
 * Where a user lands after signing in, and where the app's name leads: the start page of their roles when one is
 * set and they can open it, otherwise the highest-priority page any installed module offers them.
 */

import { useAuth } from "@/platform/auth/AuthContext";
import type { SessionDTO } from "@/platform/api/types";
import { allowed, navItemsFor, type AppModule } from "@/platform/modules";
import { appModules } from "@/app/registry";

/**
 * The first start page of the user's roles (the server lists them earliest-created role first) that is a menu item
 * of this build the user may open. A page of a module that is not installed, or one the user has no rights for,
 * is skipped and the next role's page is tried; null when none is left.
 */
export function rolesStartPage(session: SessionDTO, modules: AppModule[] = appModules): string | null {
  const items = navItemsFor(modules, session.permissions);
  for (const page of session.home_pages ?? []) {
    const path = page.split("?")[0];
    if (items.some((item) => path === item.to || path.startsWith(`${item.to}/`))) return page;
  }
  return null;
}

export function landingPathFor(session: SessionDTO | null | undefined): string {
  if (!session) return "/login";
  const chosen = rolesStartPage(session);
  if (chosen) return chosen;
  const candidates = appModules
    .flatMap((m) => m.landing ?? [])
    .filter((page) => allowed(session.permissions, page.permissions))
    .sort((a, b) => a.priority - b.priority);
  return candidates[0]?.path ?? "/admin/settings";
}

/** The menu entry that is the person's home goes first: where they start is where they look first. Other entries keep their order. */
export function homeFirst<T extends { to: string }>(items: T[], landing: string): T[] {
  const path = landing.split("?")[0];
  const home = items.find((item) => path === item.to || path.startsWith(`${item.to}/`));
  return home ? [home, ...items.filter((item) => item !== home)] : items;
}

export function useLandingPath(): string {
  const { session } = useAuth();
  return landingPathFor(session);
}
