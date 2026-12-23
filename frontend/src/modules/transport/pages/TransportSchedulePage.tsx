/**
 * The day's carrying schedule for printing: who carries, from where, at what time, after which ritual, with which
 * stops and to which final point (a cemetery, or a morgue for cremation). Omit cancelled, rejected and displaced orders.
 */

import { useToday } from "@/platform/businessDay";
import { useQuery } from "@tanstack/react-query";
import { Link, useSearchParams } from "react-router-dom";
import { Printer } from "lucide-react";
import { transportApi } from "@/modules/transport/api";
import { uk, formatDayReadable } from "@/modules/transport/i18n";
import { finalText } from "@/modules/transport/components/OrderCard";
import type { TransportOrderDTO } from "@/platform/api/types";
import { QueryError } from "@/ui/QueryError";
import { Button } from "@/ui/Button";
import { PageHeader } from "@/ui/PageHeader";

const t = uk.transport;

/** Orders to carry on the day, earliest carrying time first. */
export function carryingOrders(orders: TransportOrderDTO[]): TransportOrderDTO[] {
  return orders
    .filter((o) => o.carriers && o.status !== "rejected" && o.status !== "cancelled" && o.status !== "bumped")
    .sort((a, b) => (a.carriers!.time === b.carriers!.time ? a.id - b.id : a.carriers!.time < b.carriers!.time ? -1 : 1));
}

function CarryCard({ order: o }: { order: TransportOrderDTO }) {
  const c = o.carriers!;
  const bearers = c.bearers ?? [];
  const facts: [string, string][] = [
    [t.scheduleRitual, o.ritual ? `${o.ritual.place || "—"}, ${o.ritual.time}–${o.ritual.end}` : ""],
    [t.scheduleWhere, [c.departure, ...c.stops].filter(Boolean).join(" → ")],
    [t.car, c.car_number],
    [t.scheduleFinal, finalText(c)],
    [t.scheduleWho, bearers.join(", ")],
  ];
  return (
    <li className="rounded-card border border-border bg-surface p-4">
      <div className="flex items-baseline gap-3">
        <span className="figure text-2xl font-semibold text-text-main">{c.time}</span>
        <span className="min-w-0">
          <span className="block wrap-break-word font-medium text-text-main">{o.deceased}</span>
          <span className="block text-sm text-text-muted">
            {o.organisation.name}
            {o.military && ` · ${t.militaryBadge}`}
          </span>
        </span>
      </div>
      <dl className="mt-3 grid grid-cols-[6.5rem_1fr] gap-x-3 gap-y-1.5 text-sm">
        {facts
          .filter(([, v]) => v)
          .map(([k, v]) => (
            <div key={k} className="contents">
              <dt className="text-text-muted">{k}</dt>
              <dd className="min-w-0 wrap-break-word text-text-main">{v}</dd>
            </div>
          ))}
      </dl>
      {bearers.length === 0 && (
        <p className="mt-2 text-sm text-attention">
          {t.noBearers} · {t.crew(c.count)}
        </p>
      )}
    </li>
  );
}

export default function TransportSchedulePage() {
  const [params] = useSearchParams();
  const today = useToday();
  const raw = params.get("date");
  const day = raw && /^\d{4}-\d{2}-\d{2}$/.test(raw) ? raw : today;
  const { data, isPending, error, refetch } = useQuery({ queryKey: ["transport", "schedule", day], queryFn: () => transportApi.orders({ date: day }) });
  const rows = carryingOrders(data ?? []);

  return (
    <div className="space-y-6">
      <PageHeader
        className="print:pb-2"
        crumb={
          <Link to={`/admin/transport?date=${day}`} className="print:hidden hover:underline">
            ← {t.backToOrders}
          </Link>
        }
        title={t.scheduleTitle}
        meta={formatDayReadable(day)}
        actions={
          <Button type="button" disabled={!rows.length || Boolean(error)} className="print:hidden" onClick={() => window.print()}>
            <Printer className="h-4 w-4" aria-hidden="true" />
            {t.print}
          </Button>
        }
      />
      {error ? (
        <QueryError error={error} onRetry={() => void refetch()} />
      ) : isPending ? (
        <p className="text-sm text-text-muted">{uk.common.loading}</p>
      ) : rows.length === 0 ? (
        <p className="text-sm text-text-muted">{t.scheduleEmpty}</p>
      ) : (
        <>
        {/* Phones read one card per carrying; paper and wide screens get the table. */}
        <ul className="space-y-3 md:hidden print:hidden" aria-label={t.scheduleTitle}>
          {rows.map((o) => (
            <CarryCard key={o.id} order={o} />
          ))}
        </ul>
        <div className="hidden md:block print:block print:overflow-visible md:overflow-x-auto">
          <table className="w-full min-w-176 print:min-w-0 border-collapse text-left text-[0.9375rem] print:text-[12pt]">
            <thead>
              <tr className="border-b-2 border-ink text-sm">
                <th className="sticky left-0 bg-page py-2 pr-3 font-semibold print:static">{t.scheduleTime}</th>
                <th className="py-2 pr-3 font-semibold">{t.deceased}</th>
                <th className="py-2 pr-3 font-semibold">{t.scheduleRitual}</th>
                <th className="py-2 pr-3 font-semibold">{t.scheduleWhere}</th>
                <th className="py-2 pr-3 font-semibold">{t.scheduleFinal}</th>
                <th className="py-2 font-semibold">{t.scheduleWho}</th>
              </tr>
            </thead>
            <tbody>
              {rows.map((o) => {
                const c = o.carriers!;
                const bearers = c.bearers ?? [];
                return (
                  <tr key={o.id} className="break-inside-avoid border-b border-border align-top">
                    <td className="figure sticky left-0 whitespace-nowrap bg-page py-2.5 pr-3 text-lg font-semibold print:static">{c.time}</td>
                    <td className="py-2.5 pr-3">
                      <span className="font-medium">{o.deceased}</span>
                      {o.military && <span className="ml-2 border border-ink px-1 text-xs font-semibold uppercase">{t.militaryBadge}</span>}
                      <span className="block text-sm text-text-muted">{o.organisation.name}</span>
                    </td>
                    <td className="py-2.5 pr-3">
                      {o.ritual ? (
                        <>
                          {o.ritual.place || "—"}
                          <span className="figure block text-sm text-text-muted">
                            {o.ritual.time}–{o.ritual.end}
                          </span>
                        </>
                      ) : (
                        "—"
                      )}
                    </td>
                    <td className="py-2.5 pr-3">
                      {c.departure}
                      {c.stops.length > 0 && <span className="block text-sm text-text-muted">→ {c.stops.join(" → ")}</span>}
                      {c.car_number && <span className="block text-sm text-text-muted">{t.car}: {c.car_number}</span>}
                    </td>
                    <td className="py-2.5 pr-3">{finalText(c) || "—"}</td>
                    <td className="py-2.5">
                      <span className="block text-sm text-text-muted">{t.crew(c.count)}</span>
                      {bearers.length > 0 ? (
                        <ol className="list-decimal pl-5">
                          {bearers.map((b, i) => (
                            <li key={i}>{b}</li>
                          ))}
                        </ol>
                      ) : (
                        <span className="text-attention">{t.noBearers}</span>
                      )}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
        </>
      )}
    </div>
  );
}
