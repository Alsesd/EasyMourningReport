import { describe, expect, it } from "vitest";
import { applyLevel, areaCodes, matchArea, permissionsOutsideAreas } from "./accessLevels";
import { areas, permissions } from "./accessFixtures";

const orders = areas.find((a) => a.key === "orders.own")!;
const OTHER = ["reports.submit", "transport.orders.override"];

describe("access levels", () => {
  it("round-trips every level from any starting set and leaves other areas alone", () => {
    for (const area of areas) {
      const own = [...areaCodes(area)];
      const elsewhere = permissions.map((p) => p.code).filter((c) => !own.includes(c));
      for (let set = 0; set < 1 << own.length; set++) {
        const start = [...elsewhere, ...own.filter((_, i) => set & (1 << i))];
        for (const level of area.levels) {
          const next = applyLevel(area, start, level.key);
          expect(matchArea(area, next)).toEqual({ kind: "level", level });
          expect(next.filter((c) => !own.includes(c))).toEqual(elsewhere);
        }
        const none = applyLevel(area, start, null);
        expect(none).toEqual(elsewhere);
        expect(matchArea(area, none)).toEqual({ kind: "none" });
      }
    }
  });

  it("matches a level through covered codes and keeps them when the same level is chosen", () => {
    const held = ["orders.view", ...OTHER, "orders.create"];
    expect(matchArea(orders, held)).toMatchObject({ kind: "level", level: { key: "create" } });
    expect(applyLevel(orders, held, "create")).toBe(held);
  });

  it("keeps a held code the new level covers, and drops it when the new level does not", () => {
    expect(applyLevel(orders, ["orders.view"], "create")).toEqual(["orders.view", "orders.create"]);
    expect(applyLevel(orders, [], "create")).toEqual(["orders.create"]);
    expect(applyLevel(orders, ["orders.view", "orders.create"], "prepare")).not.toContain("orders.create");
  });

  it("calls a set no level describes special", () => {
    expect(matchArea(orders, [...OTHER, "orders.prepare"])).toEqual({ kind: "special", codes: ["orders.prepare"] });
  });

  it("finds the permissions outside every area", () => {
    expect(permissionsOutsideAreas(areas, permissions).map((p) => p.code)).toEqual(["transport.orders.override"]);
  });
});
