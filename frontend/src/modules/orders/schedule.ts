/**
 * The rituals schedule as pure layout: entries of any kind in, rows with lanes out. It knows only times and places, so a
 * new kind of entry needs nothing here.
 */

import { toMinutes } from "./draft";
import type { Ritual } from "./types";

export const endMinutes = (r: Pick<Ritual, "end">) => (r.end === "24:00" ? 1440 : toMinutes(r.end));

/** The hours the axis covers: 08:00–20:00, widened to fit the day's rituals. */
export function axisOf(items: Pick<Ritual, "start" | "end">[]): [number, number] {
  let lo = 8 * 60;
  let hi = 20 * 60;
  for (const r of items) {
    lo = Math.min(lo, Math.floor(toMinutes(r.start) / 60) * 60);
    hi = Math.max(hi, Math.ceil(endMinutes(r) / 60) * 60);
  }
  return [lo, hi];
}

/** Entries that overlap side by side: each lane holds entries that do not meet (slots without a hall can). */
export function lanesOf<T extends Pick<Ritual, "start" | "end">>(items: T[]): T[][] {
  const lanes: T[][] = [];
  for (const r of [...items].sort((a, b) => toMinutes(a.start) - toMinutes(b.start))) {
    const lane = lanes.find((l) => endMinutes(l[l.length - 1]) <= toMinutes(r.start));
    if (lane) lane.push(r);
    else lanes.push([r]);
  }
  return lanes;
}

/** A row per hall by name; the slots without a hall come last. */
export function rowsOf(items: Ritual[]): { id: number; name: string; items: Ritual[] }[] {
  const rows = new Map<number, { id: number; name: string; items: Ritual[] }>();
  for (const r of items) {
    const row = rows.get(r.place_id) ?? { id: r.place_id, name: r.place, items: [] };
    row.items.push(r);
    rows.set(r.place_id, row);
  }
  return [...rows.values()].sort((a, b) => Number(a.id === 0) - Number(b.id === 0) || a.name.localeCompare(b.name, "uk"));
}

/** How many of the caller's own entries each day has. */
export function countByDay(items: Ritual[]): Map<string, number> {
  const out = new Map<string, number>();
  for (const r of items) if (!r.hidden) out.set(r.date, (out.get(r.date) ?? 0) + 1);
  return out;
}
