/** «Замовлення»: the desk's drafts (shared by the division's desk) and the placed orders of the next days. */

import { useToday } from "@/platform/businessDay";
import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Link } from "react-router-dom";
import { CalendarClock, ChevronRight, Lock } from "lucide-react";
import { useAuth } from "@/platform/auth/AuthContext";
import { DayPicker } from "@/ui/DayPicker";
import { Input } from "@/ui/Input";
import { QueryError } from "@/ui/QueryError";
import { Select } from "@/ui/Select";
import { SkeletonRows } from "@/ui/Skeleton";
import { Switch } from "@/ui/Switch";
import { cn } from "@/ui/utils";
import { ordersApi } from "../api";
import { whoOf } from "../draft";
import { formatCurrency, formatDayShort, uk } from "../i18n";
import { OP } from "../permissions";
import type { Order } from "../types";
import { clock } from "./HoldBar";
import { stamp } from "./History";
import { Section } from "./OrderFields";
import { PaidBadge } from "./PaidBadge";
import { ProviderTag } from "./Provider";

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
          {o.details.provider && <ProviderTag small name={o.details.provider} />}
          <span className={cn("block truncate font-medium", o.status === "cancelled" ? "text-text-muted line-through" : "text-text-main")}>{whoOf(o) || t.noName}</span>
          <span className="block text-xs text-text-muted">
            {draft ? t.updated(o.updated_by, stamp(o.updated_at)) : `${t.summary(o.items.length, formatCurrency(o.sum_cents))}${o.status === "cancelled" ? ` · ${t.status.cancelled}` : ""}`}
            {o.goods_count > 0 && !draft && ` · ${t.readyOf(o.prepared_count, o.goods_count)}`}
            {!o.mine && ` · ${o.organisation_name}`}
          </span>
        </span>
        <PaidBadge order={o} />
        {!draft && o.short && <span className="shrink-0 rounded-control bg-attention-soft px-2 py-0.5 text-xs font-medium text-attention">{t.toFill()}</span>}
        {!draft && o.status === "placed" && o.transport && (
          <span className={cn("shrink-0 rounded-control px-2 py-0.5 text-xs", o.transport.needs_action ? "bg-attention-soft font-medium text-attention" : o.transport.status === "done" ? "bg-primary-soft text-primary" : "bg-surface-raised text-text-muted")}>
            {o.transport.status_label}
          </span>
        )}
        </span>
        {draft && o.reserved && (
          <span className="inline-flex max-w-32 items-center gap-1 text-xs text-primary sm:max-w-56">
            <CalendarClock className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
            <span className="truncate">{o.reservation?.name ?? t.noHall}</span>
          </span>
        )}
        {draft && live && !o.reserved && (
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
  const [provider, setProvider] = useState("");
  const drafts = useQuery({ queryKey: ["orders", "drafts"], queryFn: ordersApi.drafts, enabled: desk });
  const placed = useQuery({ queryKey: ["orders", "placed", from, all], queryFn: () => ordersApi.placed({ from, days: 7, status: all ? "all" : undefined }) });
  // Whatever week is shown: a refused booking next month needs the desk now.
  const action = useQuery({ queryKey: ["orders", "action"], queryFn: () => ordersApi.placed({ status: "action" }), refetchInterval: 60_000 });

  const reserved = (drafts.data ?? []).filter((o) => o.reserved).sort((a, b) => `${a.service_date} ${a.first_time}`.localeCompare(`${b.service_date} ${b.first_time}`));
  const live = (drafts.data ?? []).filter((o) => !o.stale && !o.reserved);
  const old = (drafts.data ?? []).filter((o) => o.stale);
  const divisions = [...new Map((placed.data?.items ?? []).map((o) => [String(o.organisation_id), o.organisation_name])).entries()];
  const providers = [...new Set((placed.data?.items ?? []).map((o) => o.details.provider).filter(Boolean))].sort();
  const words = search.trim().toLocaleLowerCase("uk");
  const shown = (placed.data?.items ?? []).filter(
    (o) =>
      (!division || String(o.organisation_id) === division) &&
      (!provider || o.details.provider === provider) &&
      (!words || `${o.deceased} ${o.details.customer} ${o.details.contact} ${o.details.contact_reserve} ${o.details.contract_no}`.toLocaleLowerCase("uk").includes(words)),
  );

  return (
    <div className="space-y-6">
      {(action.data?.items.length ?? 0) > 0 && (
        <Section id="action" title={t.needsAction} hint={t.needsActionList}>
          <Rows items={action.data?.items ?? []} />
        </Section>
      )}
      {desk && reserved.length > 0 && (
        <Section id="reservations" title={t.reservations} hint={t.reservationsHint}>
          <Rows items={reserved} draft />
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
          {(providers.length > 0 || provider) && (
            <Select aria-label={t.provider} value={provider} onChange={(e) => setProvider(e.target.value)} className="sm:w-56">
              <option value="">{t.allProviders}</option>
              {[...new Set([...providers, ...(provider ? [provider] : [])])].map((name) => (
                <option key={name}>{name}</option>
              ))}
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
