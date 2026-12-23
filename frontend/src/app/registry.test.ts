import { describe, it, expect } from "vitest";
import { readdirSync, readFileSync, statSync } from "node:fs";
import { join, relative } from "node:path";
import { appModules, navFor } from "./registry";
import { homeFirst, landingPathFor, rolesStartPage } from "./routing/landing";
import type { SessionDTO } from "@/platform/api/types";

const session = (permissions: string[], organisation: SessionDTO["organisation"] = null): SessionDTO => ({
  user_id: 1,
  login: "user",
  full_name: "",
  organisation,
  roles: [],
  permissions,
  modules: [],
  period: "2026-10",
});

describe("module registry", () => {
  it("has unique module, route and nav ids", () => {
    const ids = appModules.map((m) => m.id);
    expect(new Set(ids).size).toBe(ids.length);
    const nav = appModules.flatMap((m) => m.nav ?? []).map((n) => n.id);
    expect(new Set(nav).size).toBe(nav.length);
    const paths = appModules.flatMap((m) => m.routes).map((r) => r.path);
    expect(new Set(paths).size).toBe(paths.length);
    const sections = appModules.flatMap((m) => m.admin ?? []).map((s) => s.id);
    expect(new Set(sections).size).toBe(sections.length);
  });

  it("opens the management dashboard only with its own view permission, not with the rights to edit", () => {
    const has = (codes: string[]) => navFor(codes).some((n) => n.id === "dashboard");
    expect(has(["management.dashboard.view"])).toBe(true);
    for (const code of ["reports.review", "transport.orders.manage", "transport.orders.view_all", "platform.system.manage"]) expect(has([code])).toBe(false);
    expect(navFor(["management.dashboard.view"]).map((n) => n.id)).toEqual(["dashboard"]);
    const route = appModules.flatMap((m) => m.routes).find((r) => r.path === "dashboard");
    expect(route?.permissions).toEqual(["management.dashboard.view"]);
    // A user who holds only this permission has no other page: the dashboard is where they land.
    expect(landingPathFor(session(["management.dashboard.view"]))).toBe("/admin/dashboard");
  });

  it("builds navigation from permissions", () => {
    expect(navFor(["reports.submit"]).map((n) => n.id)).toEqual(["report"]);
    expect(navFor(["reports.review", "platform.audit.view"]).map((n) => n.id)).toEqual(["reports", "admin"]);
    expect(navFor(["transport.orders.create", "org.users.manage"]).map((n) => n.id)).toEqual(["transport", "admin"]);
    expect(navFor(["transport.orders.manage"]).map((n) => n.id)).toEqual(["transport"]);
    expect(navFor(["reports.submit", "transport.orders.create"]).map((n) => n.id)).toEqual(["report", "transport"]);
    // A module's catalogue permission alone is enough to reach the hub.
    expect(navFor(["reports.catalog.manage"]).map((n) => n.id)).toEqual(["admin"]);
  });

  it("lands every kind of user on the best page they may open", () => {
    expect(landingPathFor(session(["reports.review", "reports.submit"]))).toBe("/admin/reports");
    expect(landingPathFor(session(["reports.submit"], { id: 1, name: "Shop" }))).toBe("/report");
    expect(landingPathFor(session(["org.users.manage"], { id: 1, name: "Shop" }))).toBe("/admin/manage");
    expect(landingPathFor(session(["transport.orders.create"], { id: 1, name: "Shop" }))).toBe("/admin/transport");
    expect(landingPathFor(session(["transport.orders.manage"]))).toBe("/admin/transport");
    // Daily work decides: the desk opens orders, a store worker who only prepares opens the preparation list.
    expect(landingPathFor(session(["orders.create", "orders.view", "orders.prepare", "reports.submit", "transport.orders.create"], { id: 1, name: "Shop" }))).toBe("/admin/orders");
    expect(landingPathFor(session(["orders.view", "orders.prepare"], { id: 1, name: "Shop" }))).toBe("/admin/orders?tab=preparation");
    expect(landingPathFor(session(["transport.orders.view_all", "transport.orders.manage", "transport.orders.override"]))).toBe("/admin/transport");
    expect(landingPathFor(session(["reports.review", "management.dashboard.view", "orders.view_all", "transport.orders.view_all"]))).toBe("/admin/reports");
    expect(landingPathFor(session(["orders.view_all"]))).toBe("/admin/orders");
    expect(landingPathFor(session([]))).toBe("/admin/home");
    expect(landingPathFor(null)).toBe("/login");
  });
});

const SRC = join(__dirname, "..");

function files(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    const path = join(dir, name);
    return statSync(path).isDirectory() ? files(path) : /\.(ts|tsx)$/.test(name) ? [path] : [];
  });
}

function imports(path: string): string[] {
  return [...readFileSync(path, "utf8").matchAll(/from\s+["'](@\/[^"']+)["']/g)].map((m) => m[1]);
}

describe("frontend architecture", () => {
  it("keeps modules independent of each other and of the app shell", () => {
    const violations: string[] = [];
    for (const moduleDir of readdirSync(join(SRC, "modules"))) {
      const dir = join(SRC, "modules", moduleDir);
      if (!statSync(dir).isDirectory()) continue;
      for (const file of files(dir)) {
        for (const target of imports(file)) {
          const foreignModule = target.startsWith("@/modules/") && !target.startsWith(`@/modules/${moduleDir}/`);
          if (foreignModule || target.startsWith("@/app/")) violations.push(`${relative(SRC, file)} → ${target}`);
        }
      }
    }
    expect(violations).toEqual([]);
  });

  it("never lets the platform or ui import modules or the app shell", () => {
    const violations: string[] = [];
    for (const folder of ["platform", "ui"]) {
      for (const file of files(join(SRC, folder))) {
        if (file.endsWith(".test.tsx") || file.endsWith(".test.ts")) continue;
        for (const target of imports(file)) {
          if (target.startsWith("@/modules") || target.startsWith("@/app/")) {
            violations.push(`${relative(SRC, file)} → ${target}`);
          }
        }
      }
    }
    expect(violations).toEqual([]);
  });
});

describe("home first", () => {
  it("puts the entry of the landing page first and keeps the order of the rest", () => {
    const items = [{ to: "/report" }, { to: "/admin/orders" }, { to: "/admin/transport" }];
    expect(homeFirst(items, "/admin/orders?tab=preparation").map((i) => i.to)).toEqual(["/admin/orders", "/report", "/admin/transport"]);
    expect(homeFirst(items, "/report").map((i) => i.to)).toEqual(["/report", "/admin/orders", "/admin/transport"]);
    expect(homeFirst(items, "/admin/home")).toEqual(items);
  });
});

describe("role start pages", () => {
  const withPages = (permissions: string[], home_pages: string[]): SessionDTO => ({ ...session(permissions), home_pages });

  it("takes the start page of the earliest-created role the user can open", () => {
    expect(landingPathFor(withPages(["reports.review", "transport.orders.manage"], ["/admin/transport", "/admin/reports"]))).toBe("/admin/transport");
  });

  it("skips a page the user has no rights for and falls to the next role's page", () => {
    expect(landingPathFor(withPages(["reports.review"], ["/admin/transport", "/admin/reports"]))).toBe("/admin/reports");
  });

  it("skips a page no installed module offers, then falls back to the automatic choice", () => {
    expect(rolesStartPage(withPages(["reports.review"], ["/admin/nowhere"]))).toBeNull();
    expect(landingPathFor(withPages(["reports.review"], ["/admin/nowhere"]))).toBe("/admin/reports");
    expect(landingPathFor(withPages(["reports.review"], []))).toBe("/admin/reports");
  });

  it("keeps a page below a menu item, with its query", () => {
    expect(landingPathFor(withPages(["orders.view", "orders.prepare"], ["/admin/orders?tab=preparation"]))).toBe("/admin/orders?tab=preparation");
  });
});
