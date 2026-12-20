/**
 * «Підготовка»: goods of the placed orders of the chosen day onward (7 days) as one flat checklist for the store.
 * Per day the lines are grouped by the time they are due, overdue ones first; a line is a big tick with the name,
 * quantity and the deceased it is for.
 */

import { useToday } from "@/platform/businessDay";
import { useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Link } from "react-router-dom";
import { useAuth } from "@/platform/auth/AuthContext";
import { DayPicker } from "@/ui/DayPicker";
import { Notice, type NoticeMessage } from "@/ui/Notice";
import { QueryError } from "@/ui/QueryError";
import { SkeletonRows } from "@/ui/Skeleton";
import { Switch } from "@/ui/Switch";
import { cn } from "@/ui/utils";
import { ordersApi } from "../api";
import { formatDayReadable, uk } from "../i18n";
import { OP } from "../permissions";
import type { Order, OrderItem } from "../types";
import { stamp } from "./History";

const t = uk.orders;

interface Line {
  order: Order;
  item: OrderItem;
}

interface Group {
  key: string;
  title: string;
  overdue: boolean;
  lines: Line[];
}

/** A day's goods lines: overdue ones first, then by due time; lines without a time come last. */
export function groupByDue(orders: Order[]): Group[] {
  const groups = new Map<string, Group>();
  const add = (key: string, title: string, overdue: boolean, line: Line) => {
    const g = groups.get(key) ?? { key, title, overdue, lines: [] };
    g.lines.push(line);
    groups.set(key, g);
  };
  for (const order of orders) {
    for (const item of order.items) {
      if (item.kind === "service") continue;
      const line = { order, item };
      if (item.overdue && item.prepared_at === 0) add("overdue", t.overdueGroup, true, line);
      else if (item.due) add(item.due, t.due(item.due), false, line);
      else add("~", t.noTimeGroup, false, line);
    }
  }
  const rank = (g: Group) => (g.overdue ? "" : g.key);
  return [...groups.values()].sort((a, b) => (rank(a) < rank(b) ? -1 : rank(a) > rank(b) ? 1 : 0));
}

function PrepRow({ line, canTick, busy, onTick }: { line: Line; canTick: boolean; busy: boolean; onTick: (prepared: boolean) => void }) {
  const { order, item } = line;
  const done = item.prepared_at > 0;
  const place = order.transport?.ritual?.name;
  return (
    <li className="py-1.5">
      <label className={cn("flex min-h-[56px] items-center gap-4 rounded-control px-1", canTick && "cursor-pointer active:bg-surface-raised")}>
        <input
          type="checkbox"
          className="h-7 w-7 shrink-0 accent-[var(--primary)]"
          checked={done}
          disabled={!canTick || busy}
          onChange={(e) => onTick(e.target.checked)}
          aria-label={`${t.prepared}: ${item.name} ×${item.quantity}, ${order.deceased || t.noName}`}
        />
        <span className={cn("min-w-0 flex-1 text-base", done ? "text-text-muted line-through" : "text-text-main")}>
          <span className="font-medium">{item.name}</span> <span className="figure whitespace-nowrap font-semibold">×{item.quantity}</span>
        </span>
      </label>
      <p className="ml-12 text-xs text-text-muted">
        <Link
          to={`/admin/orders/${order.id}`}
          className="inline-block py-1.5 rounded-control text-primary hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
        >
          {order.deceased || t.noName}
        </Link>
        {place && <span> · {place}</span>}
        {done && <span> · {t.preparedBy(item.prepared_by, stamp(item.prepared_at))}</span>}
      </p>
    </li>
  );
}

export function PreparationPanel() {
  const { can } = useAuth();
  const qc = useQueryClient();
  const [from, setFrom] = useState(useToday());
  const [unready, setUnready] = useState(true);
  const [busy, setBusy] = useState(0);
  const [notice, setNotice] = useState<NoticeMessage | null>(null);
  const list = useQuery({ queryKey: ["orders", "preparation", from, unready], queryFn: () => ordersApi.preparation({ from, days: 7, unready }), refetchInterval: 60_000 });

  const tick = async (o: Order, item: OrderItem, prepared: boolean) => {
    setBusy(item.id);
    try {
      const fresh = await ordersApi.setPrepared(o.id, item.id, prepared);
      qc.setQueryData(["orders", "order", fresh.id], fresh);
      // Update this list in place rather than reloading it: a ticked line stays where it was (a mis-tap can be undone)
      // until the next regular refresh; other preparation lists reload.
      const key = ["orders", "preparation", from, unready];
      qc.setQueryData<typeof list.data>(key, (old) => (old ? { ...old, items: old.items.map((x) => (x.id === fresh.id ? fresh : x)) } : old));
      void qc.invalidateQueries({ queryKey: ["orders", "preparation"], predicate: (q) => JSON.stringify(q.queryKey) !== JSON.stringify(key) });
    } catch (err) {
      setNotice({ kind: "err", text: (err as Error).message });
    } finally {
      setBusy(0);
    }
  };

  const byDay = new Map<string, Order[]>();
  for (const o of list.data?.items ?? []) byDay.set(o.service_date, [...(byDay.get(o.service_date) ?? []), o]);

  return (
    <div className="space-y-4">
      <div className="space-y-3">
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
          <section key={day} aria-labelledby={`prep-${day}`} className="space-y-3">
            <h2 id={`prep-${day}`} className="font-serif text-lg font-semibold text-text-main">
              {formatDayReadable(day)}
            </h2>
            {groupByDue(orders).map((g) => (
              <div
                key={g.key}
                role="group"
                aria-label={g.title}
                className={cn("rounded-card border bg-surface p-3", g.overdue ? "border-destructive/50 bg-destructive/5" : "border-border")}
              >
                <h3 className={cn("figure text-sm font-semibold", g.overdue ? "text-destructive" : "text-text-muted")}>{g.title}</h3>
                <ul className="divide-y divide-border">
                  {g.lines.map((l) => (
                    <PrepRow key={l.item.id} line={l} canTick={can(OP.prepare) && l.order.mine} busy={busy === l.item.id} onTick={(p) => void tick(l.order, l.item, p)} />
                  ))}
                </ul>
              </div>
            ))}
          </section>
        ))
      )}
    </div>
  );
}
