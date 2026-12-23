/**
 * «Обряди»: everything that takes a hall or a time (placed orders, slots booked ahead, 20-minute holds, rituals from the
 * transport form), for the chosen day of a two-week strip. A wide screen shows a time axis with a row per hall, where a
 * press on free time books it; a phone shows a list by place. Other divisions' use of the same halls is «Зайнято»
 * without names. An entry opens its card.
 */

import { useToday } from "@/platform/businessDay";
import { useMemo, useRef, useState } from "react";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { CalendarClock, CalendarDays, Timer } from "lucide-react";
import { Link } from "react-router-dom";
import { Button, buttonClass } from "@/ui/Button";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/ui/Dialog";
import { DayPicker, STRIP_DAYS, stripStart } from "@/ui/DayPicker";
import { QueryError } from "@/ui/QueryError";
import { SkeletonRows } from "@/ui/Skeleton";
import { useIsWide } from "@/ui/useMediaQuery";
import { cn } from "@/ui/utils";
import { ordersApi } from "../api";
import { fromMinutes, toMinutes } from "../draft";
import { formatCurrency, formatDayReadable, shiftDay, uk } from "../i18n";
import { axisOf, countByDay, endMinutes, lanesOf, rowsOf } from "../schedule";
import type { Ritual } from "../types";
import { ProviderTag } from "./Provider";
import type { SlotDraft } from "./QuickBooking";

const t = uk.orders;

function EventCard({ ritual, onClose }: { ritual: Ritual | null; onClose: () => void }) {
  return (
    <Dialog open={ritual !== null} onOpenChange={(o) => !o && onClose()}>
      <DialogContent>
        {ritual && (
          <>
            <DialogHeader>
              {ritual.provider && (
                <p>
                  <ProviderTag name={ritual.provider} />
                </p>
              )}
              <DialogTitle>{ritual.deceased || t.noName}</DialogTitle>
              <DialogDescription>
                {formatDayReadable(ritual.date)} · {ritual.start}–{ritual.end} · {ritual.place || t.noHall}
              </DialogDescription>
            </DialogHeader>
            <dl className="grid gap-x-4 gap-y-2 text-sm sm:grid-cols-[max-content_1fr]">
              {ritual.route.length > 0 && (
                <>
                  <dt className="text-text-muted">{t.route}</dt>
                  <dd className="text-text-main">{ritual.route.join(" → ")}</dd>
                </>
              )}
              {ritual.cars.length > 0 && (
                <>
                  <dt className="text-text-muted">{t.cars}</dt>
                  <dd className="figure text-text-main">{ritual.cars.join("; ")}</dd>
                </>
              )}
              {ritual.contact && ritual.contact !== ritual.deceased && (
                <>
                  <dt className="text-text-muted">{t.contract.contact}</dt>
                  <dd className="text-text-main">{ritual.contact}</dd>
                </>
              )}
              <dt className="text-text-muted">{ritual.kind === "order" || ritual.kind === "transport" ? t.transportStatus : t.scheduleState}</dt>
              <dd className="text-text-main">{ritual.status_label}</dd>
              {ritual.items_count > 0 && (
                <>
                  <dt className="text-text-muted">{t.total}</dt>
                  <dd className="figure text-text-main">{t.summary(ritual.items_count, formatCurrency(ritual.sum_cents))}</dd>
                </>
              )}
              {ritual.prepared && (
                <>
                  <dt className="text-text-muted">{t.prepared}</dt>
                  <dd className="figure text-text-main">{t.eventPrepared(ritual.prepared)}</dd>
                </>
              )}
              {ritual.organisation && (
                <>
                  <dt className="text-text-muted">{t.division}</dt>
                  <dd className="text-text-main">{ritual.organisation}</dd>
                </>
              )}
            </dl>
            <div className="mt-4 flex justify-end gap-2">
              <Button type="button" variant="ghost" onClick={onClose}>
                {uk.common.close}
              </Button>
              {ritual.order_id > 0 && (
                <Link to={`/admin/orders/${ritual.order_id}`} className={buttonClass("primary")}>
                  {ritual.kind === "reservation" ? t.openBooking : t.openOrder}
                </Link>
              )}
            </div>
          </>
        )}
      </DialogContent>
    </Dialog>
  );
}

/** What an entry says about itself besides the name: only a settled ritual is a solid block. */
const TENTATIVE = { reservation: CalendarClock, hold: Timer } as const;

function Name({ r, wrap }: { r: Ritual; wrap?: boolean }) {
  const Icon = r.kind === "reservation" || r.kind === "hold" ? TENTATIVE[r.kind] : null;
  return (
    <span className="flex min-w-0 items-start gap-1">
      {Icon && <Icon className="h-3.5 w-3.5 shrink-0 text-primary" aria-hidden="true" />}
      <span className={wrap ? "line-clamp-2 wrap-anywhere leading-tight" : "truncate"}>{r.deceased || t.noName}</span>
    </span>
  );
}

function Block({ r, onOpen, style }: { r: Ritual; onOpen: (r: Ritual) => void; style: React.CSSProperties }) {
  if (r.hidden) {
    return (
      <div style={style} className="absolute inset-y-1 overflow-hidden rounded-control border border-border bg-surface-raised px-2 text-xs text-text-muted">
        <span className="figure">{r.start}</span> · {t.busyOther}
      </div>
    );
  }
  return (
    <button
      type="button"
      style={style}
      title={[`${r.start}–${r.end}`, r.deceased, r.provider, r.status_label].filter(Boolean).join(" · ")}
      onClick={() => onOpen(r)}
      className={cn(
        "absolute inset-y-1 overflow-hidden rounded-control border px-1.5 py-0.5 text-left text-xs leading-tight text-text-main transition-colors hover:border-primary focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-primary",
        r.kind === "reservation" || r.kind === "hold" ? "border-dashed border-primary bg-surface" : "border-primary/40 bg-primary-soft",
      )}
    >
      <span className="figure block font-medium">
        {/* An hour is too narrow for both times; the block's width shows the end. */}
        {r.start}
        <span className="sr-only">–{r.end}</span>
      </span>
      <Name r={r} wrap />
      {r.provider && <span className="block truncate font-semibold text-primary">{r.provider}</span>}
    </button>
  );
}

export function RitualsPanel({ day, onDay, onBook }: { day: string; onDay: (day: string) => void; onBook?: (slot: SlotDraft) => void }) {
  const today = useToday();
  const [from, setFrom] = useState(() => stripStart(day, today));
  const [open, setOpen] = useState<Ritual | null>(null);
  const wide = useIsWide();
  // The strip follows the chosen day only when it leaves the strip, so its days stay where they are.
  const start = day >= from && day < shiftDay(from, STRIP_DAYS) ? from : stripStart(day, today);
  if (start !== from) setFrom(start);
  const list = useQuery({ queryKey: ["orders", "rituals", start], queryFn: () => ordersApi.rituals({ from: start, days: STRIP_DAYS }), refetchInterval: 60_000, placeholderData: keepPreviousData });

  const all = list.data?.items;
  const marks = useMemo(() => countByDay(all ?? []), [all]);
  const items = (all ?? []).filter((r) => r.date === day);
  const rows = rowsOf(items);
  const [lo, hi] = axisOf(items);
  const pct = (m: number) => `${((m - lo) / (hi - lo)) * 100}%`;
  const hours = Array.from({ length: (hi - lo) / 60 + 1 }, (_, i) => lo + i * 60);
  const count = marks.get(day) ?? 0;
  const swipe = useRef<{ x: number; y: number } | null>(null);

  return (
    <div className="space-y-4">
      <DayPicker strip start={start} value={day} onChange={onDay} marks={marks} labels={{ ...t.dayLabels, day: t.pickDay }} />
      <div className="flex min-h-touch flex-wrap items-center justify-between gap-2">
        <h2 className="text-lg font-semibold text-text-main" aria-live="polite">
          {count ? t.dayLine(formatDayReadable(day), t.ritualsCount(count)) : formatDayReadable(day)}
        </h2>
        {day !== today && (
          <Button type="button" variant="ghost" onClick={() => onDay(today)}>
            {t.dayLabels.today}
          </Button>
        )}
      </div>

      {/* A sideways swipe turns the day; the strip above scrolls sideways by itself, so it is outside. */}
      <div
        className="space-y-4"
        onTouchStart={(e) => {
          const p = e.touches[0];
          swipe.current = e.touches.length === 1 && p ? { x: p.clientX, y: p.clientY } : null;
        }}
        onTouchEnd={(e) => {
          const p = e.changedTouches[0];
          const s = swipe.current;
          swipe.current = null;
          if (!p || !s) return;
          const dx = p.clientX - s.x;
          if (Math.abs(dx) > 60 && Math.abs(dx) > 1.5 * Math.abs(p.clientY - s.y)) onDay(shiftDay(day, dx < 0 ? 1 : -1));
        }}
      >
        {list.isPending ? (
          <SkeletonRows rows={4} />
        ) : list.isError ? (
          <QueryError error={list.error} onRetry={() => void list.refetch()} />
        ) : items.length === 0 ? (
          <div className="flex flex-col items-center gap-3 rounded-card border border-border bg-surface px-4 py-10 text-center shadow-card">
            <CalendarDays className="h-8 w-8 text-primary" strokeWidth={1.5} aria-hidden="true" />
            <p className="font-semibold">{t.noRituals}</p>
            <p className="text-sm text-text-muted">{t.chooseAnotherDay}</p>
          </div>
        ) : wide ? (
          <div className="overflow-x-auto rounded-card border border-border bg-surface p-3">
            <div className="min-w-[720px] pr-5">
              <div className="relative ml-40 h-6 text-xs text-text-muted" aria-hidden="true">
                {hours.map((h) => (
                  <span key={h} className="figure absolute -translate-x-1/2" style={{ left: pct(h) }}>
                    {String(h / 60).padStart(2, "0")}:00
                  </span>
                ))}
              </div>
              {rows.map((row) => (
                <div key={row.id} className="flex items-stretch border-t border-border">
                  <div className="w-40 shrink-0 py-3 pr-2 text-sm font-medium text-text-main">{row.name || t.noHall}</div>
                  <div
                    className={cn("relative flex-1", onBook && row.id > 0 && "cursor-copy")}
                    title={onBook && row.id > 0 ? t.pressToBook : undefined}
                    // A shortcut for the mouse: the same dialog as «Забронювати час», with the hall and the time filled in.
                    onClick={(e) => {
                      if (!onBook || row.id === 0 || (e.target as HTMLElement).closest("button")) return;
                      const box = e.currentTarget.getBoundingClientRect();
                      const at = lo + ((e.clientX - box.left) / box.width) * (hi - lo);
                      onBook({ day, place: row.id, start: fromMinutes(Math.floor(at / 30) * 30) });
                    }}
                  >
                    {hours.map((h) => (
                      <span key={h} className="absolute inset-y-0 border-l border-border/60" style={{ left: pct(h) }} aria-hidden="true" />
                    ))}
                    {lanesOf(row.items).map((lane, i) => (
                      <div key={i} className="relative h-20">
                        {lane.map((r, k) => (
                          <Block key={k} r={r} onOpen={setOpen} style={{ left: pct(toMinutes(r.start)), width: `calc(${pct(endMinutes(r))} - ${pct(toMinutes(r.start))})` }} />
                        ))}
                      </div>
                    ))}
                  </div>
                </div>
              ))}
            </div>
          </div>
        ) : (
          rows.map((row) => (
            <section key={row.id} aria-label={row.name || t.noHall} className="rounded-card border border-border bg-surface p-3">
              <h3 className="mb-1 font-medium text-text-main">{row.name || t.noHall}</h3>
              <ul className="divide-y divide-border">
                {row.items.map((r, i) => (
                  <li key={i}>
                    {r.hidden ? (
                      <p className="flex min-h-touch items-center gap-3 text-sm text-text-muted">
                        <span className="figure w-28 shrink-0 text-base font-semibold">
                          {r.start}–{r.end}
                        </span>
                        {t.busyOther}
                      </p>
                    ) : (
                      <button type="button" onClick={() => setOpen(r)} className="flex min-h-[48px] w-full items-center gap-3 py-1.5 text-left text-sm focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-primary">
                        <span className="figure w-28 shrink-0 text-base font-semibold text-text-main">
                          {r.start}–{r.end}
                        </span>
                        <span className="min-w-0 flex-1 text-text-main">
                          {r.provider && <ProviderTag small name={r.provider} />}
                          <Name r={r} />
                          <span className="block truncate text-xs text-text-muted">{r.status_label}</span>
                        </span>
                      </button>
                    )}
                  </li>
                ))}
              </ul>
            </section>
          ))
        )}
      </div>
      <EventCard ritual={open} onClose={() => setOpen(null)} />
    </div>
  );
}
