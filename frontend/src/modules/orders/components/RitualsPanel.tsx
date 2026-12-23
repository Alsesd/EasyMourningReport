/**
 * «Обряди»: the division's placed rituals for a week, as the transport booking holds them now. A wide screen shows
 * the chosen day as a time axis with a row per hall; a phone shows the day as a list by place. Other divisions'
 * rituals in the same halls are «Зайнято» blocks without names. A ritual opens its event card.
 */

import { useToday } from "@/platform/businessDay";
import { useRef, useState } from "react";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { CalendarDays, ChevronDown, ChevronLeft, ChevronRight } from "lucide-react";
import { Link } from "react-router-dom";
import { Button } from "@/ui/Button";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/ui/Dialog";
import { DayPicker } from "@/ui/DayPicker";
import { QueryError } from "@/ui/QueryError";
import { SkeletonRows } from "@/ui/Skeleton";
import { useIsWide } from "@/ui/useMediaQuery";
import { ordersApi } from "../api";
import { toMinutes } from "../draft";
import { formatCurrency, formatDayReadable, formatDayShort, shiftDay, uk } from "../i18n";
import type { Ritual } from "../types";

const t = uk.orders;

const endMinutes = (r: Ritual) => (r.end === "24:00" ? 1440 : toMinutes(r.end));

/** The hours the axis covers: 08:00–20:00, widened to fit the day's rituals. */
export function axisOf(items: Ritual[]): [number, number] {
  let lo = 8 * 60;
  let hi = 20 * 60;
  for (const r of items) {
    lo = Math.min(lo, Math.floor(toMinutes(r.start) / 60) * 60);
    hi = Math.max(hi, Math.ceil(endMinutes(r) / 60) * 60);
  }
  return [lo, hi];
}

function EventCard({ ritual, onClose }: { ritual: Ritual | null; onClose: () => void }) {
  return (
    <Dialog open={ritual !== null} onOpenChange={(o) => !o && onClose()}>
      <DialogContent>
        {ritual && (
          <>
            <DialogHeader>
              <DialogTitle>{ritual.deceased || t.noName}</DialogTitle>
              <DialogDescription>
                {formatDayReadable(ritual.date)} · {ritual.start}–{ritual.end} · {ritual.place}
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
              <dt className="text-text-muted">{t.transportStatus}</dt>
              <dd className="text-text-main">{ritual.status_label}</dd>
              <dt className="text-text-muted">{t.total}</dt>
              <dd className="figure text-text-main">{t.summary(ritual.items_count, formatCurrency(ritual.sum_cents))}</dd>
              {ritual.prepared && (
                <>
                  <dt className="text-text-muted">{t.prepared}</dt>
                  <dd className="figure text-text-main">{t.eventPrepared(ritual.prepared)}</dd>
                </>
              )}
              {ritual.organisation && (
                <>
                  <dt className="text-text-muted">{t.general}</dt>
                  <dd className="text-text-main">{ritual.organisation}</dd>
                </>
              )}
            </dl>
            <div className="mt-4 flex justify-end gap-2">
              <Button type="button" variant="ghost" onClick={onClose}>
                {uk.common.close}
              </Button>
              <Link to={`/admin/orders/${ritual.order_id}`} className="inline-flex min-h-touch items-center rounded-control bg-primary px-4 text-sm font-medium text-primary-fg hover:bg-primary-hover">
                {t.openOrder}
              </Link>
            </div>
          </>
        )}
      </DialogContent>
    </Dialog>
  );
}

function Block({ r, onOpen, style }: { r: Ritual; onOpen: (r: Ritual) => void; style?: React.CSSProperties }) {
  if (r.hidden) {
    return (
      <div style={style} className="absolute inset-y-1 overflow-hidden rounded-control border border-dashed border-border bg-surface-raised px-2 text-xs text-text-muted">
        <span className="figure">{r.start}</span> · {t.busyOther}
      </div>
    );
  }
  return (
    <button
      type="button"
      style={style}
      onClick={() => onOpen(r)}
      className="absolute inset-y-1 overflow-hidden rounded-control border border-primary/40 bg-primary-soft px-2 text-left text-xs text-text-main transition-colors hover:border-primary focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-primary"
    >
      <span className="figure block font-medium">
        {r.start}–{r.end}
      </span>
      <span className="block truncate">{r.deceased || t.noName}</span>
    </button>
  );
}

export function RitualsPanel() {
  const today = useToday();
  const [from, setFrom] = useState(today);
  const [day, setDay] = useState(today);
  const [picking, setPicking] = useState(false);
  const [open, setOpen] = useState<Ritual | null>(null);
  const wide = useIsWide();
  const list = useQuery({ queryKey: ["orders", "rituals", from], queryFn: () => ordersApi.rituals({ from, days: 7 }), refetchInterval: 60_000, placeholderData: keepPreviousData });

  const items = (list.data?.items ?? []).filter((r) => r.date === day);
  const count = items.filter((r) => !r.hidden).length;
  const places = [...new Map(items.map((r) => [r.place_id, r.place])).entries()];
  const [lo, hi] = axisOf(items);
  const pct = (m: number) => `${((m - lo) / (hi - lo)) * 100}%`;
  const hours = Array.from({ length: (hi - lo) / 60 + 1 }, (_, i) => lo + i * 60);

  // The fetched week follows the chosen day: stepping past its edge moves the window, so each step is one day.
  const go = (d: string) => {
    if (d < from) setFrom(shiftDay(d, -6));
    else if (d > shiftDay(from, 6)) setFrom(d);
    setDay(d);
  };
  const swipe = useRef<{ x: number; y: number } | null>(null);

  return (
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
        if (Math.abs(dx) > 60 && Math.abs(dx) > 1.5 * Math.abs(p.clientY - s.y)) go(shiftDay(day, dx < 0 ? 1 : -1));
      }}
    >
      <div className="flex max-w-lg items-center gap-2">
        <Button type="button" variant="outline" size="icon" className="h-11 w-11 shrink-0" aria-label={t.dayLabels.previous} onClick={() => go(shiftDay(day, -1))}>
          <ChevronLeft className="h-5 w-5" aria-hidden="true" />
        </Button>
        <button
          type="button"
          aria-expanded={picking}
          aria-label={t.pickDay}
          onClick={() => setPicking((v) => !v)}
          className="flex min-h-touch min-w-0 flex-1 items-center justify-center gap-1 rounded-control border border-border bg-surface px-2 text-center font-semibold text-text-main hover:bg-surface-raised focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-primary"
        >
          <span className="figure">{count ? t.dayLine(formatDayShort(day), t.ritualsCount(count)) : formatDayShort(day)}</span>
          <ChevronDown className="h-4 w-4 shrink-0 text-text-muted" aria-hidden="true" />
        </button>
        <Button type="button" variant="outline" size="icon" className="h-11 w-11 shrink-0" aria-label={t.dayLabels.next} onClick={() => go(shiftDay(day, 1))}>
          <ChevronRight className="h-5 w-5" aria-hidden="true" />
        </Button>
      </div>
      {picking && <DayPicker compact value={day} onChange={(d) => { go(d); setPicking(false); }} labels={t.dayLabels} />}
      {day !== today && (
        <Button type="button" variant="ghost" className="min-h-touch" onClick={() => go(today)}>
          {t.dayLabels.today}
        </Button>
      )}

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
          <div className="min-w-[640px]">
            <div className="relative ml-40 h-6 text-xs text-text-muted" aria-hidden="true">
              {hours.map((h) => (
                <span key={h} className="figure absolute -translate-x-1/2" style={{ left: pct(h) }}>
                  {String(h / 60).padStart(2, "0")}:00
                </span>
              ))}
            </div>
            {places.map(([pid, name]) => (
              <div key={pid} className="flex items-stretch border-t border-border">
                <div className="w-40 shrink-0 py-3 pr-2 text-sm font-medium text-text-main">{name}</div>
                <div className="relative h-16 flex-1">
                  {hours.map((h) => (
                    <span key={h} className="absolute inset-y-0 border-l border-border/60" style={{ left: pct(h) }} aria-hidden="true" />
                  ))}
                  {items
                    .filter((r) => r.place_id === pid)
                    .map((r, i) => (
                      <Block key={i} r={r} onOpen={setOpen} style={{ left: pct(toMinutes(r.start)), width: `calc(${pct(endMinutes(r))} - ${pct(toMinutes(r.start))})` }} />
                    ))}
                </div>
              </div>
            ))}
          </div>
        </div>
      ) : (
        places.map(([pid, name]) => (
          <section key={pid} aria-label={name} className="rounded-card border border-border bg-surface p-3">
            <h2 className="mb-1 font-medium text-text-main">{name}</h2>
            <ul className="divide-y divide-border">
              {items
                .filter((r) => r.place_id === pid)
                .map((r, i) => (
                  <li key={i}>
                    {r.hidden ? (
                      <p className="flex min-h-touch items-center gap-3 text-sm text-text-muted">
                        <span className="figure w-28 shrink-0 text-base font-semibold">
                          {r.start}–{r.end}
                        </span>
                        {t.busyOther}
                      </p>
                    ) : (
                      <button type="button" onClick={() => setOpen(r)} className="flex min-h-[48px] w-full items-center gap-3 text-left text-sm focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-primary">
                        <span className="figure w-28 shrink-0 text-base font-semibold text-text-main">
                          {r.start}–{r.end}
                        </span>
                        <span className="min-w-0 flex-1 text-text-main">
                          <span className="block truncate">{r.deceased || t.noName}</span>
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
      <EventCard ritual={open} onClose={() => setOpen(null)} />
    </div>
  );
}
