import { describe, expect, it } from "vitest";
import { axisOf, countByDay, lanesOf, rowsOf } from "./schedule";
import type { Ritual } from "./types";

const entry = (over: Partial<Ritual>): Ritual => ({
  kind: "order", order_id: 1, date: "2026-12-24", start: "10:00", end: "11:00", place_id: 1, place: "Зал №1", deceased: "", provider: "", contact: "", organisation: "",
  status: "", status_label: "", route: [], cars: [], sum_cents: 0, items_count: 0, prepared: "", mine: true, hidden: false, ...over,
});

describe("the schedule's layout", () => {
  it("puts entries that overlap in lanes of their own", () => {
    const a = entry({ start: "10:00", end: "11:00" });
    const b = entry({ start: "10:30", end: "11:30" });
    const c = entry({ start: "11:00", end: "12:00" });
    expect(lanesOf([c, b, a])).toEqual([[a, c], [b]]);
  });
  it("makes a row per hall, those without a hall last", () => {
    expect(rowsOf([entry({ place_id: 0, place: "" }), entry({ place_id: 2, place: "Зал №2" }), entry({}), entry({ start: "12:00" })]).map((r) => [r.name, r.items.length])).toEqual([["Зал №1", 2], ["Зал №2", 1], ["", 1]]);
  });
  it("widens the axis to the day's entries and counts only the desk's own", () => {
    expect(axisOf([entry({ start: "06:30", end: "24:00" })])).toEqual([360, 1440]);
    expect(countByDay([entry({}), entry({ hidden: true }), entry({ date: "2026-12-25" })])).toEqual(new Map([["2026-12-24", 1], ["2026-12-25", 1]]));
  });
});
