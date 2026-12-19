/**
 * A placed (or cancelled) order: read-only until «Коригування». The card shows the transport booking as the dispatcher
 * holds it now, the goods with their preparation ticks, the services, the sums and the history. «Коригування» asks
 * for a reason, opens the form (no autosave) and saves every change in one step; «Скасувати замовлення» also asks
 * for a reason.
 */

import { useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Ban, PencilLine, Printer } from "lucide-react";
import { Link } from "react-router-dom";
import { buttonClass } from "@/ui/Button";
import { useAuth } from "@/platform/auth/AuthContext";
import { Button } from "@/ui/Button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/ui/Dialog";
import { Notice, type NoticeMessage } from "@/ui/Notice";
import { cn } from "@/ui/utils";
import { errorCode, ordersApi } from "../api";
import { formFromOrder, sums, toInput, type OrderForm } from "../draft";
import { formatCurrency, formatDayReadable, uk } from "../i18n";
import { OP } from "../permissions";
import type { Catalog, Order, OrderItem, Problem } from "../types";
import { History, stamp } from "./History";
import { OrderFields, Section } from "./OrderFields";

const t = uk.orders;

function ReasonDialog({
  open,
  title,
  text,
  action,
  destructive,
  busy,
  onCancel,
  onSubmit,
}: {
  open: boolean;
  title: string;
  text: string;
  action: string;
  destructive?: boolean;
  busy?: boolean;
  onCancel: () => void;
  onSubmit: (reason: string) => void;
}) {
  const [reason, setReason] = useState("");
  const [error, setError] = useState("");
  return (
    <Dialog open={open} onOpenChange={(o) => !o && onCancel()}>
      <DialogContent>
        <form
          onSubmit={(e) => {
            e.preventDefault();
            if (reason.trim().length < 3) {
              setError(t.reasonShort);
              return;
            }
            onSubmit(reason.trim());
          }}
        >
          <DialogHeader>
            <DialogTitle>{title}</DialogTitle>
            <DialogDescription>{text}</DialogDescription>
          </DialogHeader>
          <label className="mt-4 block">
            <span className="mb-1.5 block text-sm font-medium text-text-main">{t.reason}</span>
            <textarea
              autoFocus
              rows={3}
              maxLength={500}
              value={reason}
              placeholder={t.reasonPlaceholder}
              aria-invalid={Boolean(error)}
              onChange={(e) => {
                setReason(e.target.value);
                setError("");
              }}
              className="w-full rounded-control border border-border bg-surface px-3 py-2 text-[0.9375rem] text-text-main focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
            />
            {error && <span className="mt-1 block text-sm text-destructive">{error}</span>}
          </label>
          <DialogFooter className="mt-4">
            <Button type="button" variant="ghost" onClick={onCancel}>
              {uk.common.cancel}
            </Button>
            <Button type="submit" variant={destructive ? "destructive" : "primary"} isLoading={busy}>
              {action}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

/** One goods line with its tick (for those who prepare goods) and its deadline. */
export function PrepLine({ item, canTick, busy, onTick }: { item: OrderItem; canTick: boolean; busy: boolean; onTick: (prepared: boolean) => void }) {
  const done = item.prepared_at > 0;
  return (
    // Two rows on every width: the line with its tick, then its meta, so a phone never squeezes the name.
    <li className="py-2">
      <label className={cn("flex min-h-[44px] items-center gap-3", canTick && "cursor-pointer")}>
        <input
          type="checkbox"
          className="h-5 w-5 shrink-0 accent-[var(--primary)]"
          checked={done}
          disabled={!canTick || busy}
          onChange={(e) => onTick(e.target.checked)}
          aria-label={`${t.prepared}: ${item.name} ×${item.quantity}`}
        />
        <span className={cn("min-w-0 flex-1 text-text-main", done && "text-text-muted line-through")}>
          {item.name} <span className="figure whitespace-nowrap">×{item.quantity}</span>
        </span>
        {item.overdue && !done && (
          <span className="shrink-0 rounded-control bg-destructive/10 px-2 py-0.5 text-xs font-medium text-destructive">{t.overdue}</span>
        )}
      </label>
      {(item.due || done) && (
        <p className="ml-8 flex flex-wrap gap-x-2 text-xs text-text-muted">
          {item.due && <span className="figure">{t.due(item.due)}</span>}
          {done && <span>{t.preparedBy(item.prepared_by, stamp(item.prepared_at))}</span>}
        </p>
      )}
    </li>
  );
}

/** The contract's fields at a glance on the card (the full text is on the printout). */
function ContractSummary({ order }: { order: Order }) {
  const d = order.details;
  const c = uk.orders.contract;
  const grave = [
    d.cemetery,
    d.row && `${c.row.toLowerCase()} ${d.row}`,
    d.sector && `${c.sector.toLowerCase()} ${d.sector}`,
    d.plot && `${c.plot.toLowerCase()} ${d.plot}`,
  ]
    .filter(Boolean)
    .join(", ");
  const paid = d.payment === "cash" ? [c.paymentKinds.cash, d.receipt_no && `№${d.receipt_no}`].filter(Boolean).join(" ") : c.paymentKinds[d.payment || "none"];
  const rows: [string, string][] = [
    [c.customer, d.customer],
    [c.certificate, d.certificate],
    [c.cemetery, grave],
    [c.burial_time, d.burial_time],
    [c.marker, d.marker],
    [c.ribbons, d.ribbons.join(" · ")],
    [c.other, d.other],
    [c.payment, paid],
  ];
  return (
    <Section id="contract" title={c.summary}>
      <dl className="grid gap-x-6 gap-y-2 text-sm sm:grid-cols-[max-content_1fr]">
        {rows
          .filter(([, v]) => v)
          .map(([k, v]) => (
            <div key={k} className="contents">
              <dt className="text-text-muted">{k}</dt>
              <dd className="whitespace-pre-line break-words text-text-main">{v}</dd>
            </div>
          ))}
      </dl>
    </Section>
  );
}

export function PlacedOrder({ order, catalog, onChange }: { order: Order; catalog: Catalog | undefined; onChange: (o: Order) => void }) {
  const { can } = useAuth();
  const qc = useQueryClient();
  const [notice, setNotice] = useState<NoticeMessage | null>(null);
  const [asking, setAsking] = useState<"correction" | "cancel" | null>(null);
  const [reason, setReason] = useState("");
  const [form, setForm] = useState<OrderForm | null>(null);
  const [problems, setProblems] = useState<Problem[]>([]);
  const [busy, setBusy] = useState(false);
  const [ticking, setTicking] = useState(0);

  const editable = order.status === "placed" && order.mine && can(OP.create);
  const canTick = order.status === "placed" && order.mine && can(OP.prepare);
  const correcting = form !== null;

  const availability = useQuery({
    queryKey: ["orders", "availability", form?.service_date ?? order.service_date, order.id],
    queryFn: () => ordersApi.availability(form?.service_date ?? order.service_date, order.id),
    enabled: correcting && Boolean(catalog?.bookings),
  });

  const changed = (o: Order, text: string) => {
    onChange(o);
    void qc.invalidateQueries({ queryKey: ["orders"] });
    setNotice({ kind: "ok", text });
  };

  const saveCorrection = async () => {
    if (!form) return;
    setBusy(true);
    setProblems([]);
    try {
      const o = await ordersApi.correct(order.id, {
        ...toInput(form, order.revision),
        reason,
      });
      setForm(null);
      changed(o, t.corrected);
    } catch (err) {
      const data = (
        err as {
          data?: { errors?: { loc?: (string | number)[]; msg?: string }[] };
        }
      ).data;
      const ps = (data?.errors ?? []).map((e) => ({
        field: (e.loc ?? []).slice(1).join("."),
        message: e.msg ?? "",
      }));
      setProblems(ps);
      setNotice({ kind: "err", text: (err as Error).message });
      if (errorCode(err) === "revision_conflict") {
        const fresh = await ordersApi.order(order.id);
        onChange(fresh);
        setForm(formFromOrder(fresh));
      }
    } finally {
      setBusy(false);
    }
  };

  const cancelOrder = async (why: string) => {
    setBusy(true);
    try {
      const o = await ordersApi.cancel(order.id, why);
      setAsking(null);
      changed(o, t.cancelled);
    } catch (err) {
      setNotice({ kind: "err", text: (err as Error).message });
    } finally {
      setBusy(false);
    }
  };

  const tick = async (item: OrderItem, prepared: boolean) => {
    setTicking(item.id);
    try {
      const o = await ordersApi.setPrepared(order.id, item.id, prepared);
      onChange(o);
      void qc.invalidateQueries({ queryKey: ["orders", "preparation"] });
    } catch (err) {
      setNotice({ kind: "err", text: (err as Error).message });
    } finally {
      setTicking(0);
    }
  };

  if (correcting && form) {
    const total = sums(form.lines);
    return (
      <div className="space-y-6 pb-28">
        <div role="status" className="rounded-card border border-attention/40 bg-attention-soft p-4 text-sm font-medium text-attention">
          {t.correctionBanner(reason)}
        </div>
        <Notice message={notice} onDismiss={() => setNotice(null)} dismissLabel={uk.common.close} />
        <OrderFields
          form={form}
          update={(change) => setForm((f) => (f ? change(f) : f))}
          catalog={catalog}
          availability={availability.data}
          problems={problems}
        />
        <div className="sticky bottom-0 z-10 -mx-4 flex flex-wrap items-center gap-3 border-t border-border bg-page/95 px-4 py-3 backdrop-blur sm:mx-0 sm:rounded-card sm:border">
          <p className="figure min-w-0 flex-1 text-sm font-semibold text-text-main">
            {t.total}: {formatCurrency(total.total)}
          </p>
          <Button type="button" variant="ghost" onClick={() => setForm(null)} disabled={busy}>
            {t.cancelCorrection}
          </Button>
          <Button type="button" size="lg" onClick={saveCorrection} isLoading={busy}>
            {t.saveCorrection}
          </Button>
        </div>
      </div>
    );
  }

  const goods = order.items.filter((i) => i.kind !== "service");
  const services = order.items.filter((i) => i.kind === "service");
  const tr = order.transport;

  return (
    <div className="space-y-6">
      <Notice message={notice} onDismiss={() => setNotice(null)} dismissLabel={uk.common.close} />
      {order.status === "cancelled" && (
        <p role="status" className="rounded-card border border-destructive/40 bg-destructive/5 p-4 text-sm font-medium text-destructive">
          {t.cancelledBanner}
        </p>
      )}
      <div className="flex flex-wrap gap-2">
        <Link to={`/print/order/${order.id}`} className={buttonClass("outline")}>
          <Printer className="h-4 w-4" aria-hidden="true" />
          {t.print}
        </Link>
        {editable && (
          <>
            <Button type="button" onClick={() => setAsking("correction")}>
              <PencilLine className="h-4 w-4" aria-hidden="true" />
              {t.correction}
            </Button>
            <Button type="button" variant="ghost" onClick={() => setAsking("cancel")}>
              <Ban className="h-4 w-4" aria-hidden="true" />
              {t.cancelOrder}
            </Button>
          </>
        )}
      </div>

      <Section id="summary" title={formatDayReadable(order.service_date)}>
        <dl className="grid gap-x-6 gap-y-2 text-sm sm:grid-cols-[max-content_1fr]">
          <dt className="text-text-muted">{t.deceased}</dt>
          <dd className="font-medium text-text-main">{order.deceased}</dd>
          {order.military && (
            <>
              <dt className="text-text-muted">{t.military}</dt>
              <dd className="text-text-main">✓</dd>
            </>
          )}
          {order.notes && (
            <>
              <dt className="text-text-muted">{t.notes}</dt>
              <dd className="whitespace-pre-line text-text-main">{order.notes}</dd>
            </>
          )}
          <dt className="text-text-muted">{t.total}</dt>
          <dd className="figure font-semibold text-text-main">
            {formatCurrency(order.sum_cents)}
            <span className="ml-2 font-normal text-text-muted">
              ({t.goodsSum} {formatCurrency(order.goods_sum_cents)} · {t.servicesSum} {formatCurrency(order.services_sum_cents)})
            </span>
          </dd>
          {order.placed_at > 0 && (
            <>
              <dt className="text-text-muted">{t.status[order.status]}</dt>
              <dd className="text-text-main">{t.placedAt(order.created_by, stamp(order.placed_at))}</dd>
            </>
          )}
        </dl>
      </Section>

      <ContractSummary order={order} />

      {tr && (
        <Section id="transport" title={t.transport}>
          <dl className="grid gap-x-6 gap-y-2 text-sm sm:grid-cols-[max-content_1fr]">
            <dt className="text-text-muted">{t.transportStatus}</dt>
            <dd className="font-medium text-text-main">{tr.status_label}</dd>
            {tr.delivery && (
              <>
                <dt className="text-text-muted">{t.delivery}</dt>
                <dd className="text-text-main">
                  <span className="figure">
                    {tr.delivery.start}–{tr.delivery.end}
                  </span>{" "}
                  · {[tr.delivery.from, tr.delivery.to].filter(Boolean).join(" → ")} · {tr.delivery.plate || "—"}
                </dd>
              </>
            )}
            {tr.ritual && (
              <>
                <dt className="text-text-muted">{t.ritual}</dt>
                <dd className="text-text-main">
                  <span className="figure">
                    {tr.ritual.start}–{tr.ritual.end}
                  </span>{" "}
                  · {tr.ritual.name}
                </dd>
              </>
            )}
            {tr.carriers && (
              <>
                <dt className="text-text-muted">{t.carriers}</dt>
                <dd className="text-text-main">
                  <span className="figure">
                    {tr.carriers.start}–{tr.carriers.end}
                  </span>{" "}
                  · {[tr.carriers.from, tr.carriers.to].filter(Boolean).join(" → ")} · {tr.carriers.plate || "—"}
                </dd>
              </>
            )}
          </dl>
          {tr.changes.length > 0 && (
            <div className="rounded-control border border-attention/40 bg-attention-soft p-3 text-sm">
              <p className="font-medium text-attention">{t.dispatcherChanged}</p>
              <ul className="list-disc pl-5 text-text-main">
                {tr.changes.map((c, i) => (
                  <li key={i}>{c}</li>
                ))}
              </ul>
            </div>
          )}
        </Section>
      )}

      {goods.length > 0 && (
        <Section id="prep" title={t.preparation(order.prepared_count, order.goods_count)}>
          <ul className="divide-y divide-border">
            {goods.map((it) => (
              <PrepLine key={it.id} item={it} canTick={canTick} busy={ticking === it.id} onTick={(p) => void tick(it, p)} />
            ))}
          </ul>
        </Section>
      )}

      {services.length > 0 && (
        <Section id="services-list" title={t.services}>
          <ul className="divide-y divide-border text-sm">
            {services.map((it) => (
              <li key={it.id} className="flex justify-between gap-3 py-2">
                <span className="text-text-main">
                  {it.name} ×{it.quantity}
                </span>
                <span className="figure text-text-main">{formatCurrency(it.sum_cents)}</span>
              </li>
            ))}
          </ul>
        </Section>
      )}

      {order.history && order.history.length > 0 && (
        <Section id="history" title={t.history}>
          <History events={order.history} />
        </Section>
      )}

      <ReasonDialog
        key={asking ?? "none"}
        open={asking !== null}
        title={asking === "cancel" ? t.cancelTitle : t.correctionTitle}
        text={asking === "cancel" ? t.cancelText : t.correctionText}
        action={asking === "cancel" ? t.cancelOrder : t.startCorrection}
        destructive={asking === "cancel"}
        busy={busy}
        onCancel={() => setAsking(null)}
        onSubmit={(why) => {
          if (asking === "cancel") {
            void cancelOrder(why);
            return;
          }
          setReason(why);
          setForm(formFromOrder(order));
          setAsking(null);
        }}
      />
    </div>
  );
}
