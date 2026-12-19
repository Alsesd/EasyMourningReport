/**
 * «Підготовка»: placed orders of today and the next 6 days with goods to prepare, by date and earliest deadline.
 * Each row shows progress and overdue lines; opening it lists the goods with their ticks.
 */

import { useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Link } from "react-router-dom";
import { ChevronDown } from "lucide-react";
import { useAuth } from "@/platform/auth/AuthContext";
import { AnimatedCollapse } from "@/ui/AnimatedCollapse";
import { DayPicker } from "@/ui/DayPicker";
import { Notice, type NoticeMessage } from "@/ui/Notice";
import { QueryError } from "@/ui/QueryError";
import { SkeletonRows } from "@/ui/Skeleton";
import { Switch } from "@/ui/Switch";
import { cn } from "@/ui/utils";
import { ordersApi } from "../api";
import { formatDayReadable, todayIso, uk } from "../i18n";
import { OP } from "../permissions";
import type { Order } from "../types";
import { PrepLine } from "./PlacedOrder";

const t = uk.orders;

function PrepOrder({ o, canTick, onTicked, onError }: { o: Order; canTick: boolean; onTicked: (o: Order) => void; onError: (m: string) => void }) {
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(0);
  const goods = o.items.filter((i) => i.kind !== "service");
  const overdue = goods.filter((i) => i.overdue).length;
  const place = o.transport?.ritual?.name ?? "";
  const tick = async (id: number, prepared: boolean) => {
    setBusy(id);
    try {
      onTicked(await ordersApi.setPrepared(o.id, id, prepared));
    } catch (err) {
      onError((err as Error).message);
    } finally {
      setBusy(0);
    }
  };
  const full = o.prepared_count === o.goods_count;
  return (
    <li className="py-1">
      <button
        type="button"
        aria-expanded={open}
        aria-label={t.expand(o.deceased || t.noName)}
        onClick={() => setOpen((v) => !v)}
        className="flex min-h-[56px] w-full items-center gap-3 px-1 text-left transition-colors hover:bg-surface-raised focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
      >
        <span className="figure w-14 shrink-0 text-sm font-medium text-text-main">{o.first_time || "—"}</span>
        <span className="min-w-0 flex-1">
          <span className="block truncate font-medium text-text-main">{o.deceased || t.noName}</span>
          {place && <span className="block truncate text-xs text-text-muted">{place}</span>}
        </span>
        <span className={cn("figure text-sm", full ? "text-primary" : "text-text-main")}>{t.readyOf(o.prepared_count, o.goods_count)}</span>
        {overdue > 0 && <span className="rounded-control bg-destructive/10 px-2 py-0.5 text-xs font-medium text-destructive">{t.overdueCount(overdue)}</span>}
        <ChevronDown className={cn("h-4 w-4 shrink-0 text-text-muted transition-transform", open && "rotate-180")} aria-hidden="true" />
      </button>
      <AnimatedCollapse open={open}>
        <div className="pb-2 pl-4 sm:pl-[4.25rem]">
          <ul className="divide-y divide-border">
            {goods.map((it) => (
              <PrepLine key={it.id} item={it} canTick={canTick && o.mine} busy={busy === it.id} onTick={(p) => void tick(it.id, p)} />
            ))}
          </ul>
          <Link to={`/admin/orders/${o.id}`} className="mt-1 inline-flex min-h-[44px] items-center text-sm text-primary hover:underline">
            {t.openOrder}
          </Link>
        </div>
      </AnimatedCollapse>
    </li>
  );
}

export function PreparationPanel() {
  const { can } = useAuth();
  const qc = useQueryClient();
  const [from, setFrom] = useState(todayIso());
  const [unready, setUnready] = useState(true);
  const [notice, setNotice] = useState<NoticeMessage | null>(null);
  const key = ["orders", "preparation", from, unready];
  const list = useQuery({ queryKey: key, queryFn: () => ordersApi.preparation({ from, days: 7, unready }), refetchInterval: 60_000 });

  const ticked = (o: Order) => {
    qc.setQueryData(["orders", "order", o.id], o);
    void qc.invalidateQueries({ queryKey: ["orders", "preparation"] });
  };

  const byDay = new Map<string, Order[]>();
  for (const o of list.data?.items ?? []) byDay.set(o.service_date, [...(byDay.get(o.service_date) ?? []), o]);

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center gap-3">
        <DayPicker value={from} onChange={setFrom} labels={t.dayLabels} />
        <Switch checked={unready} onChange={setUnready} label={t.onlyUnready} onText={t.onlyUnready} offText={t.onlyUnready} />
      </div>
      <Notice message={notice} onDismiss={() => setNotice(null)} dismissLabel={uk.common.close} />
      {list.isPending ? (
        <SkeletonRows rows={4} />
      ) : list.isError ? (
        <QueryError error={list.error} onRetry={() => void list.refetch()} />
      ) : byDay.size === 0 ? (
        <p className="text-sm text-text-muted">{t.noPreparation}</p>
      ) : (
        [...byDay].map(([day, orders]) => (
          <section key={day} aria-labelledby={`prep-${day}`} className="rounded-card border border-border bg-surface p-3 sm:p-4">
            <h2 id={`prep-${day}`} className="font-serif text-lg font-semibold text-text-main">
              {formatDayReadable(day)}
            </h2>
            <ul className="divide-y divide-border">
              {orders.map((o) => (
                <PrepOrder key={o.id} o={o} canTick={can(OP.prepare)} onTicked={ticked} onError={(m) => setNotice({ kind: "err", text: m })} />
              ))}
            </ul>
          </section>
        ))
      )}
    </div>
  );
}
