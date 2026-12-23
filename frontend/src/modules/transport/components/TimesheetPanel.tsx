/**
 * The «Графік» tab: one week of who holds which car and which hall or morgue, and when they are free.
 * Wide screens get a grid (a row per car or place, a column per day, a track over the visible hours);
 * phones pick a day and get one full-width track per car or place. Choosing a cell opens the day's detail:
 * the bookings and the free windows. Desks see other organisations' bookings only as «Зайнято».
 */

import { Fragment, useEffect, useMemo, useRef, useState, type KeyboardEvent } from "react";
import { useQuery } from "@tanstack/react-query";
import { useSearchParams } from "react-router-dom";
import { Building2, CarFront, ChevronLeft, ChevronRight, Plus, Shield, X } from "lucide-react";
import { transportApi } from "@/modules/transport/api";
import { OrderStatus } from "@/modules/transport/components/StatusPill";
import { POLL_MS, useToday } from "@/modules/transport/hooks";
import { formatDayReadable, shiftDay, uk } from "@/modules/transport/i18n";
import { SEES_ALL, TP } from "@/modules/transport/permissions";
import {
  bookingSpan,
  busySpans,
  cellFree,
  cellSegments,
  clock,
  dayHead,
  dayLong,
  hourTicks,
  partLabel,
  placeInWindow,
  rangeDays,
  spanText,
  spansText,
  visibleWindow,
  weekLabel,
  weekStart,
  type Segment,
  type Span,
} from "@/modules/transport/timesheet";
import type { ScheduleBooking, ScheduleResource } from "@/modules/transport/types";
import { useAuth } from "@/platform/auth/AuthContext";
import { Button } from "@/ui/Button";
import { LedgerSection } from "@/ui/LedgerSection";
import { SkeletonRows } from "@/ui/Skeleton";
import { cn } from "@/ui/utils";

const t = uk.transport;
const s = t.sheet;

type Filter = "all" | "cars" | "places";
type Group = "car" | "mourning_house" | "morgue";
const GROUPS: Group[] = ["car", "mourning_house", "morgue"];
const GROUP_TITLE: Record<Group, string> = { car: t.tabs.fleet, mourning_house: t.placeGroups.mourning_house, morgue: t.placeGroups.morgue };

/** The hatch that marks another organisation's booking (works in both themes: it is drawn in the muted ink). */
const HATCH = { backgroundImage: "repeating-linear-gradient(135deg, var(--muted-text) 0 2px, transparent 2px 5px)" };

/** Who a booking is for, as far as the caller may see it. */
function bookingWho(b: ScheduleBooking): string {
  return [b.title, b.organisation].filter(Boolean).join(", ");
}

/** The look of a done booking of our own (or in the staff view); the legend uses it too. */
const DONE_OWN = "border border-primary bg-primary/20";

/**
 * How a segment is drawn: own (or staff view) solid spruce, military dark ink, others hatched. A done booking (it no
 * longer holds the resource) keeps a full-strength outline over a light fill of the same ink, so it stays visible
 * against the free track (WCAG 1.4.11: 3:1), never a faded block.
 */
function segmentLook(b: ScheduleBooking, staff: boolean): { className: string; style?: React.CSSProperties } {
  if (b.military) return { className: b.holds ? "bg-text-main" : "border border-text-main bg-text-main/20" };
  if (staff || b.mine) return { className: b.holds ? "bg-primary" : DONE_OWN };
  if (!b.holds) return { className: "border border-dashed border-text-muted bg-surface" };
  return { className: "border border-text-muted/70 bg-surface", style: HATCH };
}

/** A car typed as free text on an old order and never added to the fleet (the server sends it as `plate:…`). */
function isFreePlate(r: ScheduleResource): boolean {
  return r.key.startsWith("plate:");
}

/** The cell's key in `data-cell`, used to find the cell button again (focus after closing, arrow keys). */
function cellKey(resource: string, day: string): string {
  return `${resource}|${day}`;
}

/** True when nothing up the tree hides the element (the phone and wide layouts are both mounted, one hidden by CSS). */
function isShown(el: HTMLElement): boolean {
  if (!el.isConnected) return false;
  for (let n: HTMLElement | null = el; n; n = n.parentElement) {
    if (globalThis.getComputedStyle?.(n).display === "none") return false;
  }
  return true;
}

/** Move focus to a heading (made focusable for it) without scrolling. */
function focusHeading(id: string) {
  const h = document.getElementById(id);
  if (!h) return;
  if (!h.hasAttribute("tabindex")) h.setAttribute("tabindex", "-1");
  h.focus({ preventScroll: true });
}

/** The day's spoken summary: busy spans with who (when visible), then the cell's own free windows. */
function cellLabel(resource: ScheduleResource, day: string, segments: Segment[]): string {
  const busy = segments
    .map((seg) => {
      const who = bookingWho(seg.booking);
      const extra = [who, seg.booking.military ? s.military : "", seg.booking.holds ? "" : s.done].filter(Boolean).join(", ");
      return `${spanText(seg)}${extra ? ` (${extra})` : ""}`;
    })
    .join(", ");
  return s.cell(resource.label, dayLong(day), busy, spansText(cellFree(segments)));
}

function ResourceName({ r, compact }: { r: ScheduleResource; compact?: boolean }) {
  const Icon = r.kind === "car" ? CarFront : Building2;
  return (
    <span className="flex min-w-0 items-start gap-2">
      <Icon className="mt-0.5 h-4 w-4 shrink-0 text-text-muted" aria-hidden="true" />
      <span className="min-w-0">
        <span className={cn("block wrap-break-word font-semibold text-text-main", r.kind === "car" ? "figure" : "text-sm", compact && "leading-snug")}>{r.label}</span>
        <span className="block wrap-break-word text-xs font-normal text-text-muted">
          {r.kind === "car" ? r.note : s.kinds[r.kind]}
          {r.kind !== "car" && r.note ? ` · ${r.note}` : ""}
          {isFreePlate(r) ? (
            <span className="rounded-control border border-border px-1">{s.notInFleet}</span>
          ) : (
            !r.active && <span className="ml-1 rounded-control border border-border px-1">{s.inactive}</span>
          )}
        </span>
      </span>
    </span>
  );
}

/** A horizontal track of one resource-day over the view; busy segments drawn on the free ground. */
function Track({ segments, view, ticks, staff, past, size = "md" }: { segments: Segment[]; view: Span; ticks: number[]; staff: boolean; past: boolean; size?: "md" | "lg" }) {
  return (
    <span
      aria-hidden="true"
      className={cn(
        "relative block w-full overflow-hidden rounded-[3px] border",
        size === "lg" ? "h-9" : "h-6",
        past ? "border-border bg-surface-raised" : "border-primary/20 bg-primary-soft",
      )}
    >
      {ticks
        .filter((m) => m > view.start && m < view.end)
        .map((m) => (
          <span key={m} className="absolute inset-y-0 w-px bg-text-muted/15" style={{ left: `${placeInWindow({ start: m, end: m }, view).left}%` }} />
        ))}
      {segments.map((seg, i) => {
        const { left, width } = placeInWindow(seg, view);
        const look = segmentLook(seg.booking, staff);
        return (
          <span
            key={`${seg.booking.source}${seg.booking.id}-${seg.booking.part}-${i}`}
            className={cn("absolute inset-y-0.5 min-w-[3px]", seg.fromBefore ? "rounded-r-[2px]" : seg.toAfter ? "rounded-l-[2px]" : "rounded-[2px]", look.className)}
            style={{ left: `${left}%`, width: `${width}%`, ...look.style }}
          />
        );
      })}
    </span>
  );
}

/** Hour labels over a track (06, 10, 14, 18, 22). `narrow`: in the week grid only the ends and the middle below xl. */
function Scale({ view, ticks, className, narrow }: { view: Span; ticks: number[]; className?: string; narrow?: boolean }) {
  const middle = Math.floor((ticks.length - 1) / 2);
  return (
    <span aria-hidden="true" className={cn("relative block h-4 text-[0.6875rem] leading-4 text-text-muted", className)}>
      {ticks.map((m, i) => (
        <span
          key={m}
          className={cn(
            "figure absolute top-0",
            // Only the window's own ends hug the edge; the marks between them are centred on their lines.
            m === view.start ? "" : m === view.end ? "-translate-x-full" : "-translate-x-1/2",
            narrow && i !== 0 && i !== ticks.length - 1 && i !== middle && "hidden xl:inline",
          )}
          style={{ left: `${placeInWindow({ start: m, end: m }, view).left}%` }}
        >
          {clock(m).slice(0, 2)}
        </span>
      ))}
    </span>
  );
}

function Legend({ staff }: { staff: boolean }) {
  const item = (swatch: React.ReactNode, label: string) => (
    <li className="flex items-center gap-2">
      {swatch}
      <span>{label}</span>
    </li>
  );
  const box = "inline-block h-3.5 w-6 shrink-0 rounded-[2px]";
  return (
    <ul aria-label={s.legendLabel} className="flex flex-wrap gap-x-5 gap-y-2 text-sm text-text-muted">
      {item(<span className={cn(box, "border border-primary/20 bg-primary-soft")} aria-hidden="true" />, s.legendFree)}
      {item(<span className={cn(box, "bg-primary")} aria-hidden="true" />, staff ? s.legendOwn : s.legendOwnDesk)}
      {!staff && item(<span className={cn(box, "border border-text-muted/70 bg-surface")} style={HATCH} aria-hidden="true" />, s.legendOther)}
      {item(<span className={cn(box, "bg-text-main")} aria-hidden="true" />, s.legendMilitary)}
      {item(<span className={cn(box, DONE_OWN)} aria-hidden="true" />, s.legendDone)}
    </ul>
  );
}

function RunStatusWord({ status }: { status: string }) {
  return <span className="whitespace-nowrap text-sm font-medium text-text-muted">{t.runStatuses[status] ?? status}</span>;
}

export function TimesheetPanel() {
  const { can } = useAuth();
  const staff = can(...SEES_ALL);
  const desk = can(TP.create);
  const [, setParams] = useSearchParams();
  const today = useToday();
  const [picked, setPicked] = useState<string | null>(null);
  const from = picked ?? weekStart(today);
  const days = useMemo(() => rangeDays(from, 7), [from]);
  const [filter, setFilter] = useState<Filter>("all");
  const [selected, setSelected] = useState<{ resource: string; day: string } | null>(null);
  const [phoneDay, setPhoneDay] = useState<string | null>(null);
  const [focusCell, setFocusCell] = useState<{ resource: string; day: string } | null>(null);
  const detailRef = useRef<HTMLDivElement>(null);
  const tableRef = useRef<HTMLTableElement>(null);
  /** The cell button that opened the detail: focus goes back to it when the detail closes. */
  const triggerRef = useRef<HTMLButtonElement | null>(null);

  const schedule = useQuery({
    queryKey: ["transport", "timesheet", from, 7],
    queryFn: () => transportApi.schedule({ from, days: 7 }),
    refetchInterval: POLL_MS * 2,
  });
  const allResources = useMemo(() => schedule.data?.resources ?? [], [schedule.data]);
  const resources = allResources.filter((r) => filter === "all" || (filter === "cars" ? r.kind === "car" : r.kind !== "car"));
  const cells = useMemo(() => cellSegments(schedule.data?.bookings ?? []), [schedule.data]);
  const segs = (key: string, day: string) => cells.get(`${key}|${day}`) ?? [];
  const view = useMemo(() => {
    const all: Segment[] = [];
    for (const r of resources) for (const d of days) all.push(...(cells.get(`${r.key}|${d}`) ?? []));
    return visibleWindow(all);
  }, [resources, days, cells]);
  const ticks = hourTicks(view);
  const inWeek = days.includes(today);
  const dayShown = phoneDay && days.includes(phoneDay) ? phoneDay : inWeek ? today : days[0];

  // A week change drops a selection that is no longer on screen (and keeps focus on the page if it was inside it).
  useEffect(() => {
    if (selected && !days.includes(selected.day)) {
      const inside = detailRef.current?.contains(document.activeElement) ?? false;
      setSelected(null);
      if (inside) globalThis.setTimeout(() => focusHeading("timesheet-title"), 0);
    }
  }, [days, selected]);

  /** Open the cell's detail and move focus to its heading; pressing the open cell again closes it (focus stays there). */
  const choose = (resource: string, day: string, el: HTMLButtonElement) => {
    if (selected && selected.resource === resource && selected.day === day) {
      setSelected(null);
      return;
    }
    setSelected({ resource, day });
    triggerRef.current = el;
    const reduce = globalThis.matchMedia?.("(prefers-reduced-motion: reduce)").matches;
    globalThis.setTimeout(() => {
      focusHeading("timesheet-day-title");
      detailRef.current?.scrollIntoView?.({ block: "nearest", behavior: reduce ? "auto" : "smooth" });
    }, 0);
  };
  /** Close the detail and give focus back to the cell that opened it (or the same cell in the layout now shown). */
  const closeDetail = () => {
    const sel = selected;
    setSelected(null);
    const trigger = triggerRef.current;
    let target: HTMLElement | null = trigger && isShown(trigger) ? trigger : null;
    if (!target && sel) {
      const key = cellKey(sel.resource, sel.day);
      target = Array.from(document.querySelectorAll<HTMLButtonElement>("button[data-cell]")).find((b) => b.dataset.cell === key && isShown(b)) ?? null;
    }
    if (target) target.focus();
    else focusHeading("timesheet-title");
  };
  const moveWeek = (delta: number) => {
    setPicked(shiftDay(from, delta * 7));
    setPhoneDay(null);
  };
  const busyCount = (day: string) => resources.reduce((n, r) => n + segs(r.key, day).length, 0);
  // The filter hides the detail of a resource it hides; resetting the filter brings it back.
  const selectedResource = selected ? resources.find((r) => r.key === selected.resource) : undefined;
  const groups = GROUPS.map((g) => ({ g, items: resources.filter((r) => r.kind === g) })).filter((x) => x.items.length > 0);
  /** The grid's rows in the order they are drawn (the group headers are not cells). */
  const rows = groups.flatMap((x) => x.items);
  const onScreen = (c: { resource: string; day: string } | null) => !!c && days.includes(c.day) && rows.some((r) => r.key === c.resource);
  /** The one grid cell in the tab order (roving tabindex); the arrow keys move it. */
  const tabCell = onScreen(focusCell) ? focusCell : onScreen(selected) ? selected : rows.length > 0 ? { resource: rows[0].key, day: inWeek ? today : days[0] } : null;
  const onGridKey = (e: KeyboardEvent<HTMLButtonElement>, ri: number, di: number) => {
    let r = ri;
    let d = di;
    switch (e.key) {
      case "ArrowLeft":
        d -= 1;
        break;
      case "ArrowRight":
        d += 1;
        break;
      case "ArrowUp":
        r -= 1;
        break;
      case "ArrowDown":
        r += 1;
        break;
      case "Home":
        d = 0;
        if (e.ctrlKey) r = 0;
        break;
      case "End":
        d = days.length - 1;
        if (e.ctrlKey) r = rows.length - 1;
        break;
      default:
        return;
    }
    e.preventDefault();
    r = Math.max(0, Math.min(rows.length - 1, r));
    d = Math.max(0, Math.min(days.length - 1, d));
    const next = { resource: rows[r].key, day: days[d] };
    setFocusCell(next);
    const key = cellKey(next.resource, next.day);
    Array.from(tableRef.current?.querySelectorAll<HTMLButtonElement>("button[data-cell]") ?? [])
      .find((b) => b.dataset.cell === key)
      ?.focus();
  };

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center gap-3">
        <div className="flex items-center gap-1.5">
          <Button type="button" variant="outline" size="icon" aria-label={s.previousWeek} onClick={() => moveWeek(-1)}>
            <ChevronLeft className="h-5 w-5" aria-hidden="true" />
          </Button>
          <p className="figure min-w-48 px-2 text-center text-base font-semibold text-text-main sm:text-lg" aria-live="polite">
            {weekLabel(from)}
          </p>
          <Button type="button" variant="outline" size="icon" aria-label={s.nextWeek} onClick={() => moveWeek(1)}>
            <ChevronRight className="h-5 w-5" aria-hidden="true" />
          </Button>
        </div>
        {!inWeek && (
          <Button
            type="button"
            variant="outline"
            onClick={() => {
              setPicked(null);
              setPhoneDay(null);
            }}
          >
            {s.thisWeek}
          </Button>
        )}
        <div role="group" aria-label={s.filterLabel} className="inline-flex overflow-hidden rounded-control border border-border sm:ml-auto">
          {(["all", "cars", "places"] as const).map((f) => (
            <button
              key={f}
              type="button"
              aria-pressed={filter === f}
              onClick={() => setFilter(f)}
              className={cn(
                "min-h-touch px-4 text-sm font-medium focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-primary",
                filter === f ? "bg-primary text-primary-fg" : "bg-surface text-text-main hover:bg-surface-raised",
              )}
            >
              {s.filters[f]}
            </button>
          ))}
        </div>
      </div>

      <div className="space-y-2">
        <p className="max-w-prose text-sm text-text-muted">{s.hint}</p>
        <Legend staff={staff} />
      </div>

      <LedgerSection
        id="timesheet"
        title={s.title}
        description={schedule.isError ? (schedule.error as Error).message : resources.length > 0 ? s.resourceCount(resources.length) : undefined}
      >
        {schedule.isLoading ? (
          <SkeletonRows rows={4} />
        ) : schedule.isError && !schedule.data ? (
          // A failed first load is not an empty fleet: say so and offer a retry.
          <div role="alert" className="flex flex-wrap items-center justify-between gap-3 px-1 py-6">
            <p className="text-sm text-destructive">{t.loadFailed}</p>
            <Button type="button" variant="outline" onClick={() => void schedule.refetch()}>
              {uk.common.retry}
            </Button>
          </div>
        ) : resources.length === 0 ? (
          <p className="px-1 py-6 text-sm text-text-muted">{allResources.length === 0 ? s.empty : s.emptyFilter}</p>
        ) : (
          <>
            {/* Wide screens: the week grid. */}
            <div className="hidden overflow-x-auto pb-1 md:block">
              <table ref={tableRef} className="w-full min-w-208 table-fixed border-collapse">
                <caption className="sr-only">{`${s.title}: ${weekLabel(from)}. ${s.gridKeys}`}</caption>
                <colgroup>
                  <col className="w-46" />
                  {days.map((d) => (
                    <col key={d} />
                  ))}
                </colgroup>
                <thead>
                  <tr className="border-b border-ink">
                    <th scope="col" className="sticky left-0 z-10 bg-page px-1 pb-2 text-left align-bottom text-xs font-medium text-text-muted">
                      {s.resource}
                    </th>
                    {days.map((d) => {
                      const h = dayHead(d);
                      const isToday = d === today;
                      return (
                        <th key={d} scope="col" aria-current={isToday ? "date" : undefined} className={cn("px-1 pb-1 pt-1 text-left align-bottom font-normal", isToday && "bg-primary/5")}>
                          <span className="flex items-baseline gap-1.5">
                            <span className={cn("text-xs uppercase", isToday ? "font-semibold text-primary" : h.weekend ? "text-destructive" : "text-text-muted")}>{h.weekday}</span>
                            <span className={cn("figure text-lg font-semibold leading-tight", isToday ? "text-primary" : "text-text-main")}>{h.day}</span>
                            {isToday && <span className="hidden rounded-control bg-primary px-1.5 text-[0.6875rem] font-semibold text-primary-fg xl:inline">{s.today}</span>}
                          </span>
                          <Scale view={view} ticks={ticks} className="mt-0.5" narrow />
                        </th>
                      );
                    })}
                  </tr>
                </thead>
                <tbody>
                  {groups.map(({ g, items }) => (
                    <Fragment key={g}>
                      {groups.length > 1 && (
                        <tr>
                          <th scope="colgroup" colSpan={8} className="sticky left-0 bg-page px-1 pb-1 pt-4 text-left text-xs font-semibold uppercase text-text-muted">
                            {GROUP_TITLE[g]}
                          </th>
                        </tr>
                      )}
                      {items.map((r) => (
                        <tr key={r.key} className={cn("border-b border-border", !r.active && !isFreePlate(r) && "opacity-70")}>
                          <th scope="row" className="sticky left-0 z-10 bg-page px-1 py-1.5 text-left align-middle font-normal">
                            <ResourceName r={r} compact />
                          </th>
                          {days.map((d, di) => {
                            const list = segs(r.key, d);
                            const isSel = selected?.resource === r.key && selected.day === d;
                            const ri = rows.indexOf(r);
                            return (
                              <td key={d} className={cn("px-0.5 py-1 align-middle", d === today && "bg-primary/5")}>
                                <button
                                  type="button"
                                  data-cell={cellKey(r.key, d)}
                                  tabIndex={tabCell?.resource === r.key && tabCell.day === d ? 0 : -1}
                                  aria-label={cellLabel(r, d, list)}
                                  aria-pressed={isSel}
                                  onClick={(e) => choose(r.key, d, e.currentTarget)}
                                  onFocus={() => setFocusCell({ resource: r.key, day: d })}
                                  onKeyDown={(e) => onGridKey(e, ri, di)}
                                  className={cn(
                                    "flex min-h-touch w-full items-center rounded-control px-1 transition-colors hover:bg-surface-raised focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-primary motion-reduce:transition-none",
                                    isSel && "bg-surface-raised ring-2 ring-primary",
                                  )}
                                >
                                  <Track segments={list} view={view} ticks={ticks} staff={staff} past={d < today} />
                                </button>
                              </td>
                            );
                          })}
                        </tr>
                      ))}
                    </Fragment>
                  ))}
                </tbody>
              </table>
            </div>

            {/* Phones: pick a day, then one row per car or place. */}
            <div className="space-y-4 md:hidden">
              <div role="group" aria-label={s.daysLabel} className="grid grid-cols-7 gap-1 pt-3">
                {days.map((d) => {
                  const h = dayHead(d);
                  const on = d === dayShown;
                  const isToday = d === today;
                  const n = busyCount(d);
                  return (
                    <button
                      key={d}
                      type="button"
                      aria-pressed={on}
                      aria-current={isToday ? "date" : undefined}
                      aria-label={s.dayChip(`${dayLong(d)}${isToday ? `, ${s.today}` : ""}`, n)}
                      onClick={() => {
                        setPhoneDay(d);
                        // The open detail follows the chosen day: the same car or place, now on that day.
                        setSelected((cur) => (cur && cur.day !== d ? { resource: cur.resource, day: d } : cur));
                      }}
                      className={cn(
                        "flex min-h-touch flex-col items-center rounded-control border px-0.5 py-1 focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-primary",
                        on ? "border-primary bg-primary text-primary-fg" : isToday ? "border-primary bg-surface text-text-main" : "border-border bg-surface text-text-main",
                      )}
                    >
                      <span className={cn("text-[0.6875rem] uppercase", !on && (h.weekend ? "text-destructive" : "text-text-muted"))}>{h.weekday}</span>
                      <span className="figure text-base font-semibold leading-tight">{h.day}</span>
                      <span className={cn("figure text-[0.6875rem] leading-none", !on && "text-text-muted")}>{n > 0 ? n : "·"}</span>
                    </button>
                  );
                })}
              </div>
              <p className="text-sm font-medium text-text-main">{formatDayReadable(dayShown)}</p>
              <div>
                <Scale view={view} ticks={ticks} className="ml-0" />
                <ul>
                  {resources.map((r) => {
                    const list = segs(r.key, dayShown);
                    const free = cellFree(list);
                    const busy = busySpans(list);
                    const isSel = selected?.resource === r.key && selected.day === dayShown;
                    return (
                      <li key={r.key} className="border-b border-border">
                        <button
                          type="button"
                          data-cell={cellKey(r.key, dayShown)}
                          aria-label={cellLabel(r, dayShown, list)}
                          aria-pressed={isSel}
                          onClick={(e) => choose(r.key, dayShown, e.currentTarget)}
                          className={cn("block w-full space-y-1.5 px-1 py-2.5 text-left focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-primary", isSel && "bg-surface-raised")}
                        >
                          <ResourceName r={r} />
                          <Track segments={list} view={view} ticks={ticks} staff={staff} past={dayShown < today} />
                          <span className="block text-xs text-text-muted">
                            {busy.length > 0 && (
                              <>
                                {s.busy}: <span className="figure text-text-main">{spansText(busy)}</span> ·{" "}
                              </>
                            )}
                            {free.length > 0 ? (
                              <>
                                {s.freeLine("")}
                                <span className="figure text-primary">{spansText(free)}</span>
                              </>
                            ) : (
                              s.noFree
                            )}
                          </span>
                        </button>
                      </li>
                    );
                  })}
                </ul>
              </div>
            </div>
          </>
        )}
      </LedgerSection>

      <div ref={detailRef}>
        {selected && selectedResource ? (
          <DayDetail
            resource={selectedResource}
            day={selected.day}
            segments={segs(selected.resource, selected.day)}
            view={view}
            ticks={ticks}
            staff={staff}
            today={today}
            onClose={closeDetail}
            onNewOrder={desk && selected.day >= today ? () => setParams({ tab: "orders", date: selected.day, new: "1" }, { replace: true }) : undefined}
          />
        ) : (
          resources.length > 0 && <p className="hidden text-sm text-text-muted md:block">{s.pickHint}</p>
        )}
      </div>
    </div>
  );
}

function DayDetail({
  resource,
  day,
  segments,
  view,
  ticks,
  staff,
  today,
  onClose,
  onNewOrder,
}: {
  resource: ScheduleResource;
  day: string;
  segments: Segment[];
  view: Span;
  ticks: number[];
  staff: boolean;
  today: string;
  onClose: () => void;
  onNewOrder?: () => void;
}) {
  const free = cellFree(segments);
  return (
    <LedgerSection
      id="timesheet-day"
      title={
        <span className="flex flex-wrap items-baseline gap-x-2">
          <span className={resource.kind === "car" ? "figure" : undefined}>{resource.label}</span>
          <span className="text-base text-text-muted">{formatDayReadable(day)}</span>
        </span>
      }
      description={resource.kind === "car" ? resource.note || s.kinds.car : s.kinds[resource.kind]}
      actions={
        onNewOrder ? (
          <Button type="button" onClick={onNewOrder}>
            <Plus className="h-4 w-4" aria-hidden="true" />
            {s.newOrderHere}
          </Button>
        ) : undefined
      }
      aside={
        <Button type="button" variant="ghost" size="icon" aria-label={s.close} onClick={onClose}>
          <X className="h-4 w-4" aria-hidden="true" />
        </Button>
      }
    >
      <div className="space-y-1 px-1 pt-3">
        <Scale view={view} ticks={ticks} />
        <Track segments={segments} view={view} ticks={ticks} staff={staff} past={day < today} size="lg" />
      </div>
      {segments.length === 0 ? (
        <p className="px-1 py-4 text-sm text-text-muted">{s.detailEmpty}</p>
      ) : (
        <ul className="mt-2">
          {segments.map((seg, i) => {
            const b = seg.booking;
            const span = bookingSpan(b, day);
            const who = bookingWho(b);
            return (
              <li key={`${b.source}${b.id}-${b.part}-${i}`} className={cn("grid gap-x-4 gap-y-1 border-b border-border px-1 py-3 sm:grid-cols-[11rem_1fr_auto] sm:items-baseline", !b.holds && "opacity-70")}>
                <span className="figure text-lg font-semibold text-text-main">
                  {span ? spanText(span) : spanText(seg)}
                  {seg.fromBefore && <span className="block text-xs font-normal text-text-muted">{s.fromBefore}</span>}
                </span>
                <span className="min-w-0">
                  <span className="block text-sm font-semibold text-text-main">{partLabel(b.part)}</span>
                  <span className="block wrap-break-word text-sm text-text-muted">{who || s.busy}</span>
                </span>
                <span className="flex flex-wrap items-center gap-2 sm:justify-end">
                  {b.military && (
                    <span className="inline-flex items-center gap-1 rounded-control bg-text-main px-2 py-0.5 text-xs font-semibold text-page">
                      <Shield className="h-3.5 w-3.5" aria-hidden="true" />
                      {t.militaryBadge}
                    </span>
                  )}
                  {b.source === "run" ? <RunStatusWord status={b.status} /> : b.source === "hold" ? <span className="whitespace-nowrap text-sm font-medium text-text-muted">{s.hold}</span> : <OrderStatus status={b.status} />}
                </span>
              </li>
            );
          })}
        </ul>
      )}
      <p className="px-1 py-3 text-sm">
        {free.length > 0 ? (
          <>
            <span className="text-text-muted">{s.freeLine("")}</span>
            <span className="figure font-medium text-primary">{spansText(free)}</span>
          </>
        ) : (
          <span className="text-text-muted">{s.noFree}</span>
        )}
      </p>
    </LedgerSection>
  );
}
