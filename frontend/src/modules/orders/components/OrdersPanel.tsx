/** «Замовлення»: the desk's drafts (shared by the division's desk) and the placed orders of the next days. */

import { useToday } from "@/platform/businessDay";
import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Link } from "react-router-dom";
import { ChevronRight, Lock } from "lucide-react";
import { useAuth } from "@/platform/auth/AuthContext";
import { DayPicker } from "@/ui/DayPicker";
import { Input } from "@/ui/Input";
import { QueryError } from "@/ui/QueryError";
import { Select } from "@/ui/Select";
import { SkeletonRows } from "@/ui/Skeleton";
import { Switch } from "@/ui/Switch";
import { cn } from "@/ui/utils";
import { ordersApi } from "../api";
import { formatCurrency, formatDayShort, uk } from "../i18n";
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
        className="flex min-h-[56px] items-center gap-3 px-1 py-2.5 transition-colors hover:bg-surface-raised focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-primary"
      >
        <span className="figure w-24 shrink-0 text-sm text-text-main">
          {formatDayShort(o.service_date)}
          {o.first_time && <span className="block text-text-muted">{o.first_time}</span>}
        </span>
        {/* Phones: the status under the name, so the name keeps the width. */}
        <span className="flex min-w-0 flex-1 flex-col items-start gap-1 sm:flex-row sm:items-center sm:gap-3">
        <span className="w-full min-w-0 sm:flex-1">
          <span className={cn("block truncate font-medium", o.status === "cancelled" ? "text-text-muted line-through" : "text-text-main")}>{o.deceased || t.noName}</span>
          <span className="block text-xs text-text-muted">
            {draft ? t.updated(o.updated_by, stamp(o.updated_at)) : `${t.summary(o.items.length, formatCurrency(o.sum_cents))}${o.status === "cancelled" ? ` · ${t.status.cancelled}` : ""}`}
            {o.goods_count > 0 && !draft && ` · ${t.readyOf(o.prepared_count, o.goods_count)}`}
            {!o.mine && ` · ${o.organisation_name}`}
          </span>
        </span>
        {!draft && o.status === "placed" && o.transport && (
          <span className={cn("shrink-0 rounded-control px-2 py-0.5 text-xs", o.transport.needs_action ? "bg-attention-soft font-medium text-attention" : o.transport.status === "done" ? "bg-primary-soft text-primary" : "bg-surface-raised text-text-muted")}>
            {o.transport.status_label}
          </span>
        )}
        </span>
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

function Rows({ items, draft }: { items: Order[]; draft?: boolean }) {
  return (
    <ul className="divide-y divide-border">
      {items.map((o) => (
        <Row key={o.id} o={o} draft={draft} />
      ))}
    </ul>
  );
}

export function OrdersPanel() {
  const { can } = useAuth();
  const desk = can(OP.create);
  const [from, setFrom] = useState(useToday());
  const [all, setAll] = useState(false);
  const [search, setSearch] = useState("");
  const [division, setDivision] = useState("");
  const drafts = useQuery({ queryKey: ["orders", "drafts"], queryFn: ordersApi.drafts, enabled: desk });
  const placed = useQuery({ queryKey: ["orders", "placed", from, all], queryFn: () => ordersApi.placed({ from, days: 7, status: all ? "all" : undefined }) });
  // Whatever week is shown: a refused booking next month needs the desk now.
  const action = useQuery({ queryKey: ["orders", "action"], queryFn: () => ordersApi.placed({ status: "action" }), refetchInterval: 60_000 });

  const live = (drafts.data ?? []).filter((o) => !o.stale);
  const old = (drafts.data ?? []).filter((o) => o.stale);
  const divisions = [...new Map((placed.data?.items ?? []).map((o) => [String(o.organisation_id), o.organisation_name])).entries()];
  const words = search.trim().toLocaleLowerCase("uk");
  const shown = (placed.data?.items ?? []).filter(
    (o) => (!division || String(o.organisation_id) === division) && (!words || `${o.deceased} ${o.details.customer}`.toLocaleLowerCase("uk").includes(words)),
  );

  return (
    <div className="space-y-6">
      {(action.data?.items.length ?? 0) > 0 && (
        <Section id="action" title={t.needsAction} hint={t.needsActionList}>
          <Rows items={action.data?.items ?? []} />
        </Section>
      )}
      {desk && (drafts.isPending || drafts.isError || live.length > 0) && (
        <Section id="drafts" title={t.drafts} hint={t.draftsHint}>
          {drafts.isPending ? <SkeletonRows rows={2} /> : drafts.isError ? <QueryError error={drafts.error} onRetry={() => void drafts.refetch()} /> : <Rows items={live} draft />}
        </Section>
      )}
      <Section id="placed" title={t.placed}>
        <div className="flex flex-wrap items-center gap-3">
          <DayPicker className="min-w-0 max-w-full" value={from} onChange={setFrom} labels={t.dayLabels} />
          <Input type="search" value={search} onChange={(e) => setSearch(e.target.value)} aria-label={t.search} placeholder={t.search} className="sm:w-72" />
          {(divisions.length > 1 || division) && (
            <Select aria-label={t.division} value={division} onChange={(e) => setDivision(e.target.value)} className="sm:w-56">
              <option value="">{t.allDivisions}</option>
              {divisions.map(([id, name]) => (
                <option key={id} value={id}>
                  {name}
                </option>
              ))}
              {division && !divisions.some(([id]) => id === division) && <option value={division}>—</option>}
            </Select>
          )}
          <Switch checked={all} onChange={setAll} label={t.showCancelled} onText={t.showCancelled} offText={t.showCancelled} />
        </div>
        {placed.isPending ? (
          <SkeletonRows rows={3} />
        ) : placed.isError ? (
          <QueryError error={placed.error} onRetry={() => void placed.refetch()} />
        ) : shown.length === 0 ? (
          <p className="text-sm text-text-muted">{placed.data.items.length === 0 ? t.noPlaced : t.nothingFound}</p>
        ) : (
          <Rows items={shown} />
        )}
      </Section>
      {desk && old.length > 0 && (
        <Section id="old-drafts" title={t.oldDrafts} hint={t.oldDraftsHint}>
          <Rows items={old} draft />
        </Section>
      )}
    </div>
  );
}
