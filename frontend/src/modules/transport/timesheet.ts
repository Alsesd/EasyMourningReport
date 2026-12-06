/**
 * Pure helpers of the «Графік» time sheet and of the order form's busy hints: weeks that start on Monday,
 * bookings cut into days at midnight, busy and free windows inside the visible part of a day, and the car block a
 * draft order would hold (the same rule as the server: one block from pickup to the cemetery or morgue).
 */

import { uk } from "./i18n";
import type { ScheduleBooking } from "./types";

const t = uk.transport;

/** Minutes in a day. */
export const DAY = 1440;
/** The part of the day the tracks show unless a booking lies outside it: 06:00–22:00. */
export const DEFAULT_WINDOW: Span = { start: 6 * 60, end: 22 * 60 };
/** A car trip and a ritual on the normal path (the server stores them per order). */
export const TRIP_MINUTES = 120;
export const RITUAL_MINUTES = 60;

/** A stretch of one day in minutes from its midnight; `end` may pass 1440 for a block that runs into the next day. */
export interface Span {
  start: number;
  end: number;
}

/** "09:30" -> 570; anything else -> null. */
export function toMinutes(value: string): number | null {
  const m = /^([01]\d|2[0-3]):([0-5]\d)$/.exec(value);
  return m ? Number(m[1]) * 60 + Number(m[2]) : null;
}

/** 570 -> "09:30"; the end of a day stays "24:00"; past midnight wraps (1500 -> "01:00"). */
export function clock(min: number): string {
  if (min === DAY) return "24:00";
  const m = ((Math.round(min) % DAY) + DAY) % DAY;
  return `${String(Math.floor(m / 60)).padStart(2, "0")}:${String(m % 60).padStart(2, "0")}`;
}

/** "09:00–13:00", with «(наступного дня)» when the end falls after midnight. */
export function spanText(s: Span): string {
  return `${clock(s.start)}–${clock(s.end)}${s.end > DAY ? ` ${t.sheet.nextDay}` : ""}`;
}

export function spansText(spans: Span[]): string {
  return spans.map(spanText).join(", ");
}

/** Whole days since 1970-01-01 of a YYYY-MM-DD date (UTC calendar arithmetic, no time zones). */
function dayNumber(day: string): number {
  const [y, m, d] = day.split("-").map(Number);
  return Math.round(Date.UTC(y, m - 1, d) / 86_400_000);
}

function dayOf(n: number): string {
  const d = new Date(n * 86_400_000);
  return `${d.getUTCFullYear()}-${String(d.getUTCMonth() + 1).padStart(2, "0")}-${String(d.getUTCDate()).padStart(2, "0")}`;
}

/** "YYYY-MM-DDTHH:MM" as absolute minutes since 1970 (wall clock); null when malformed. */
export function stampMinutes(stamp: string): number | null {
  const m = /^(\d{4}-\d{2}-\d{2})T(\d{2}):(\d{2})/.exec(stamp);
  if (!m) return null;
  return dayNumber(m[1]) * DAY + Number(m[2]) * 60 + Number(m[3]);
}

/** The Monday of the week that holds day. */
export function weekStart(day: string): string {
  const n = dayNumber(day);
  // 1970-01-01 was a Thursday: (n + 3) % 7 is 0 on Mondays.
  return dayOf(n - (((n + 3) % 7) + 7) % 7);
}

/** The n days from start. */
export function rangeDays(start: string, n = 7): string[] {
  const s = dayNumber(start);
  return Array.from({ length: n }, (_, i) => dayOf(s + i));
}

const dayMonth = new Intl.DateTimeFormat("uk-UA", { day: "numeric", month: "long", timeZone: "UTC" });
const weekdayLong = new Intl.DateTimeFormat("uk-UA", { weekday: "long", timeZone: "UTC" });
const weekdayShort = new Intl.DateTimeFormat("uk-UA", { weekday: "short", timeZone: "UTC" });

function utcNoon(day: string): Date {
  const [y, m, d] = day.split("-").map(Number);
  return new Date(Date.UTC(y, m - 1, d, 12));
}

/** «7–13 грудня 2026», «30 листопада – 6 грудня 2026», «29 грудня 2026 – 4 січня 2027». */
export function weekLabel(start: string, n = 7): string {
  const end = dayOf(dayNumber(start) + n - 1);
  const [ys, ms] = start.split("-");
  const [ye, me] = end.split("-");
  const a = dayMonth.format(utcNoon(start));
  const b = dayMonth.format(utcNoon(end));
  if (ys !== ye) return `${a} ${ys} – ${b} ${ye}`;
  if (ms !== me) return `${a} – ${b} ${ye}`;
  return `${Number(start.slice(8))}–${b} ${ye}`;
}

/** «понеділок 7 грудня» (for the cells' spoken names). */
export function dayLong(day: string): string {
  return `${weekdayLong.format(utcNoon(day))} ${dayMonth.format(utcNoon(day))}`;
}

/** { weekday: "пн", day: 7, weekend } for the column headers and the day chips. */
export function dayHead(day: string): { weekday: string; day: number; weekend: boolean } {
  const date = utcNoon(day);
  return { weekday: weekdayShort.format(date).replace(".", ""), day: date.getUTCDate(), weekend: date.getUTCDay() % 6 === 0 };
}

/** The part of a booking that falls on one day. */
export interface Segment extends Span {
  booking: ScheduleBooking;
  /** It started the day before / goes on after midnight. */
  fromBefore: boolean;
  toAfter: boolean;
}

/**
 * Bookings cut at midnight into per-day segments, keyed `${resource}|${day}`, each list sorted by start.
 * A block of 23:00–01:00 gives 23:00–24:00 on its day and 00:00–01:00 on the next one.
 */
export function cellSegments(bookings: ScheduleBooking[]): Map<string, Segment[]> {
  const cells = new Map<string, Segment[]>();
  for (const b of bookings) {
    const s = stampMinutes(b.start);
    const e = stampMinutes(b.end);
    if (s === null || e === null || e <= s) continue;
    for (let d = Math.floor(s / DAY); d * DAY < e; d++) {
      const base = d * DAY;
      const key = `${b.resource}|${dayOf(d)}`;
      const seg: Segment = { start: Math.max(s, base) - base, end: Math.min(e, base + DAY) - base, booking: b, fromBefore: s < base, toAfter: e > base + DAY };
      const list = cells.get(key);
      if (list) list.push(seg);
      else cells.set(key, [seg]);
    }
  }
  for (const list of cells.values()) list.sort((a, b) => a.start - b.start || a.end - b.end);
  return cells;
}

/** The segments of one resource on one day. */
export function daySegments(bookings: ScheduleBooking[], resource: string, day: string): Segment[] {
  return cellSegments(bookings.filter((b) => b.resource === resource)).get(`${resource}|${day}`) ?? [];
}

/** Overlapping or touching spans joined, in order. */
export function mergeSpans(spans: Span[]): Span[] {
  const sorted = [...spans].filter((s) => s.end > s.start).sort((a, b) => a.start - b.start);
  const out: Span[] = [];
  for (const s of sorted) {
    const last = out[out.length - 1];
    if (last && s.start <= last.end) last.end = Math.max(last.end, s.end);
    else out.push({ start: s.start, end: s.end });
  }
  return out;
}

/** What blocks new bookings on that day (bookings that hold the resource), merged. */
export function busySpans(segments: Segment[]): Span[] {
  return mergeSpans(segments.filter((s) => s.booking.holds));
}

/** The free gaps inside the window, given the day's segments. */
export function freeWindows(segments: Segment[], window: Span = DEFAULT_WINDOW): Span[] {
  const free: Span[] = [];
  let at = window.start;
  for (const b of busySpans(segments)) {
    if (b.end <= at) continue;
    if (b.start >= window.end) break;
    if (b.start > at) free.push({ start: at, end: b.start });
    at = Math.max(at, b.end);
  }
  if (at < window.end) free.push({ start: at, end: window.end });
  return free;
}

/**
 * The free windows of one resource-day: inside 06:00–22:00, widened only by that day's own segments, so other cars,
 * the filter or the week on screen never change what one cell says is free.
 */
export function cellFree(segments: Segment[]): Span[] {
  return freeWindows(segments, visibleWindow(segments));
}

/** The window the tracks show: 06:00–22:00, widened to whole hours to cover every segment given. */
export function visibleWindow(segments: Iterable<Span>): Span {
  let { start, end } = DEFAULT_WINDOW;
  for (const s of segments) {
    start = Math.min(start, Math.floor(s.start / 60) * 60);
    end = Math.max(end, Math.ceil(s.end / 60) * 60);
  }
  return { start: Math.max(0, start), end: Math.min(DAY, end) };
}

/**
 * Hour marks of the scale: every four hours from the window's start, and always its end. A four-hour mark less than
 * three hours before the end gives way to the end (06–24 → 06, 10, 14, 18, 24), so the labels never crowd and the
 * track's right edge is always named.
 */
export function hourTicks(window: Span): number[] {
  const ticks: number[] = [];
  for (let m = window.start; m < window.end; m += 240) ticks.push(m);
  if (ticks.length > 1 && window.end - ticks[ticks.length - 1] < 180) ticks.pop();
  ticks.push(window.end);
  return ticks;
}

/** Left offset and width in percent of a span inside the window (clamped). */
export function placeInWindow(s: Span, window: Span): { left: number; width: number } {
  const len = window.end - window.start;
  const a = Math.max(s.start, window.start);
  const b = Math.min(s.end, window.end);
  return { left: ((a - window.start) / len) * 100, width: (Math.max(0, b - a) / len) * 100 };
}

/** What the booking is, in the dispatcher's words. */
export function partLabel(part: ScheduleBooking["part"]): string {
  return t.sheet.parts[part] ?? part;
}

/** The booking's own time span on the day it is shown (full times, «(наступного дня)» past midnight). */
export function bookingSpan(b: { start: string; end: string }, day: string): Span | null {
  const s = stampMinutes(b.start);
  const e = stampMinutes(b.end);
  if (s === null || e === null) return null;
  const base = dayNumber(day) * DAY;
  return { start: s - base, end: e - base };
}

/** The input of {@link carBlock}: the parts of a draft order with their typed times. */
export interface BlockDraft {
  delivery: { on: boolean; time: string };
  ritual: { on: boolean; time: string };
  carriers: { on: boolean; time: string };
  /** The carriers go in the delivery's car (the switch, or the same fleet car picked twice). */
  oneCar: boolean;
  tripMinutes?: number;
  ritualMinutes?: number;
  /** Override: a carrying time typed in wins over the ritual's end. */
  explicitCarry?: boolean;
}

/** When the carriers start: right after the ritual when there is one, else the typed time. */
export function carryStart(d: BlockDraft): number | null {
  if (!d.carriers.on) return null;
  const typed = toMinutes(d.carriers.time);
  if (d.explicitCarry && typed !== null) return typed;
  if (d.ritual.on) {
    const r = toMinutes(d.ritual.time);
    return r === null ? null : r + (d.ritualMinutes ?? RITUAL_MINUTES);
  }
  return typed;
}

export interface CarBlock extends Span {
  part: "route" | "delivery" | "carry";
}

/**
 * The car blocks a draft would hold (server rule): one car for both parts holds ONE block from the earlier start to
 * the later start plus a trip; otherwise each part holds its own trip. Parts with an unfinished time are left out.
 */
export function carBlock(d: BlockDraft): CarBlock[] {
  const trip = d.tripMinutes ?? TRIP_MINUTES;
  const td = d.delivery.on ? toMinutes(d.delivery.time) : null;
  const tc = carryStart(d);
  if (td !== null && tc !== null && d.oneCar) return [{ part: "route", start: Math.min(td, tc), end: Math.max(td, tc) + trip }];
  const out: CarBlock[] = [];
  if (td !== null) out.push({ part: "delivery", start: td, end: td + trip });
  if (tc !== null) out.push({ part: "carry", start: tc, end: tc + trip });
  return out;
}

/** True when two spans overlap (touching ends are free). */
export function overlaps(a: Span, b: Span): boolean {
  return a.start < b.end && b.start < a.end;
}
