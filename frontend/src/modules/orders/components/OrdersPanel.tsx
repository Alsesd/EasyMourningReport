/** «Замовлення»: the desk's drafts (shared by the division's desk) and the placed orders of the next days. */

import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Link } from "react-router-dom";
import { ChevronRight, Lock, Plus } from "lucide-react";
import { useAuth } from "@/platform/auth/AuthContext";
import { buttonClass } from "@/ui/Button";
import { DayPicker } from "@/ui/DayPicker";
import { QueryError } from "@/ui/QueryError";
import { SkeletonRows } from "@/ui/Skeleton";
import { Switch } from "@/ui/Switch";
import { cn } from "@/ui/utils";
import { ordersApi } from "../api";
import { formatCurrency, formatDayShort, todayIso, uk } from "../i18n";
import { OP } from "../permissions";
import type { Order } from "../types";
import { clock } from "./HoldBar";
import { stamp } from "./History";
import { Section } from "./OrderFields";

const t = uk.orders;

function Row({ o, draft }: { o: Order; draft?: boolean }) {
  const live = o.hold_until && o.hold_until * 1000 > Date.now();
  return (
    <li>
      <Link
        to={`/admin/orders/${o.id}`}
        className="flex min-h-[56px] items-center gap-3 px-1 py-2.5 transition-colors hover:bg-surface-raised focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
      >
        <span className="figure w-24 shrink-0 text-sm text-text-main">
          {formatDayShort(o.service_date)}
          {o.first_time && <span className="block text-text-muted">{o.first_time}</span>}
        </span>
        <span className="min-w-0 flex-1">
          <span className={cn("block truncate font-medium", o.status === "cancelled" ? "text-text-muted line-through" : "text-text-main")}>{o.deceased || t.noName}</span>
          <span className="block text-xs text-text-muted">
            {draft ? t.updated(o.updated_by, stamp(o.updated_at)) : `${t.summary(o.items.length, formatCurrency(o.sum_cents))}${o.status === "cancelled" ? ` · ${t.status.cancelled}` : ""}`}
            {o.goods_count > 0 && !draft && ` · ${t.readyOf(o.prepared_count, o.goods_count)}`}
          </span>
        </span>
        {draft && o.stale && <span className="rounded-control bg-attention-soft px-2 py-0.5 text-xs text-attention">{t.stale}</span>}
        {draft && live && (
          <span className="inline-flex items-center gap-1 text-xs text-primary">
            <Lock className="h-3.5 w-3.5" aria-hidden="true" />
            {t.heldUntil(clock(o.hold_until as number))}
          </span>
        )}
        <ChevronRight className="h-4 w-4 shrink-0 text-text-muted" aria-hidden="true" />
      </Link>
    </li>
  );
}

export function OrdersPanel() {
  const { can } = useAuth();
  const desk = can(OP.create);
  const [from, setFrom] = useState(todayIso());
  const [all, setAll] = useState(false);
  const drafts = useQuery({ queryKey: ["orders", "drafts"], queryFn: ordersApi.drafts, enabled: desk });
  const placed = useQuery({ queryKey: ["orders", "placed", from, all], queryFn: () => ordersApi.placed({ from, days: 7, status: all ? "all" : undefined }) });

  return (
    <div className="space-y-6">
      {desk && (
        <Link to="/admin/orders/new" className={buttonClass("primary", "lg")}>
          <Plus className="h-5 w-5" aria-hidden="true" />
          {t.newOrder}
        </Link>
      )}
      {desk && (
        <Section id="drafts" title={t.drafts} hint={t.draftsHint}>
          {drafts.isPending ? (
            <SkeletonRows rows={2} />
          ) : drafts.isError ? (
            <QueryError error={drafts.error} onRetry={() => void drafts.refetch()} />
          ) : drafts.data.length === 0 ? (
            <p className="text-sm text-text-muted">{t.noDrafts}</p>
          ) : (
            <ul className="divide-y divide-border">
              {drafts.data.map((o) => (
                <Row key={o.id} o={o} draft />
              ))}
            </ul>
          )}
        </Section>
      )}
      <Section id="placed" title={t.placed}>
        <div className="flex flex-wrap items-center gap-3">
          <DayPicker value={from} onChange={setFrom} labels={t.dayLabels} />
          <Switch checked={all} onChange={setAll} label={t.showCancelled} onText={t.showCancelled} offText={t.showCancelled} />
        </div>
        {placed.isPending ? (
          <SkeletonRows rows={3} />
        ) : placed.isError ? (
          <QueryError error={placed.error} onRetry={() => void placed.refetch()} />
        ) : placed.data.items.length === 0 ? (
          <p className="text-sm text-text-muted">{t.noPlaced}</p>
        ) : (
          <ul className="divide-y divide-border">
            {placed.data.items.map((o) => (
              <Row key={o.id} o={o} />
            ))}
          </ul>
        )}
      </Section>
    </div>
  );
}
