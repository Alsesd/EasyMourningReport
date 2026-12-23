/** Calendar arithmetic of the day pickers: months as weeks from Monday, short names, and a typed day. */

import { shiftDay } from "@/platform/i18n";

const weekdayShort = new Intl.DateTimeFormat("uk-UA", { weekday: "short", timeZone: "UTC" });
const monthShort = new Intl.DateTimeFormat("uk-UA", { month: "short", timeZone: "UTC" });

const utc = (day: string) => {
  const [y, m, d] = day.split("-").map(Number);
  return new Date(Date.UTC(y, m - 1, d, 12));
};

export const isDay = (day: string) => /^\d{4}-\d{2}-\d{2}$/.test(day);

export function dayParts(day: string) {
  const date = utc(day);
  return {
    weekday: weekdayShort.format(date).replace(".", ""),
    day: date.getUTCDate(),
    month: monthShort.format(date).replace(".", ""),
    weekend: date.getUTCDay() % 6 === 0,
  };
}

/** "пн" … "нд". */
export const WEEKDAYS = Array.from({ length: 7 }, (_, i) => dayParts(shiftDay("2026-11-02", i)).weekday);

/** The weeks a month's page shows, Monday first, with the neighbouring months' days that fill them. */
export function monthWeeks(month: string): string[][] {
  const first = `${month}-01`;
  const lead = (utc(first).getUTCDay() + 6) % 7;
  const weeks: string[][] = [];
  for (let day = shiftDay(first, -lead); weeks.length === 0 || day.slice(0, 7) <= month; day = shiftDay(day, 7)) {
    weeks.push(Array.from({ length: 7 }, (_, i) => shiftDay(day, i)));
  }
  return weeks;
}

/**
 * A day as people type it: "8", "8.11", "08112026", "8.11.26". A missing month or year means the nearest such day from
 * today on. "" when it is not a day of the calendar.
 */
export function parseDay(text: string, today: string): string {
  const compact = /^\s*(\d{2})(\d{2})(\d{4}|\d{2})?\s*$/.exec(text);
  const parts = compact ? compact.slice(1).filter(Boolean) : (text.match(/\d+/g) ?? []);
  if (parts.length === 0 || parts.length > 3) return "";
  const [d, m, y] = parts.map(Number);
  const make = (year: number, month: number) => {
    const iso = `${year}-${String(month).padStart(2, "0")}-${String(d).padStart(2, "0")}`;
    return shiftDay(iso, 0) === iso ? iso : "";
  };
  if (y !== undefined) return make(y < 100 ? 2000 + y : y, m);
  const [ty, tm] = today.split("-").map(Number);
  if (m !== undefined) {
    const thisYear = make(ty, m);
    return thisYear >= today ? thisYear : make(ty + 1, m) || thisYear;
  }
  for (let i = 0; i < 12; i++) {
    const iso = make(ty + Math.floor((tm - 1 + i) / 12), ((tm - 1 + i) % 12) + 1);
    if (iso >= today) return iso;
  }
  return "";
}
