/**
 * A placed (or cancelled) order: read-only until «Коригування». The card shows the transport booking as the dispatcher
 * holds it now, the goods with their preparation ticks, the services, the sums and the history. «Коригування» asks
 * for a reason, opens the form (no autosave) and saves every change in one step; «Скасувати замовлення» also asks
 * for a reason.
 */

import { useState, type ReactNode } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { AlertTriangle, Ban, CarFront, Circle, ChevronDown, PencilLine, Printer, Wallet } from "lucide-react";
import { Link } from "react-router-dom";
import { buttonClass } from "@/ui/Button";
import { useAuth } from "@/platform/auth/AuthContext";
import { AnimatedCollapse } from "@/ui/AnimatedCollapse";
import { Button } from "@/ui/Button";
import { useConfirm } from "@/ui/ConfirmDialog";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/ui/Dialog";
import { Notice, type NoticeMessage } from "@/ui/Notice";
import { cn } from "@/ui/utils";
import { errorCode, ordersApi } from "../api";
import { goToField, problemsOf } from "../problems";
import { formFromOrder, toInput, type OrderForm } from "../draft";
import { formatCurrency, formatDayReadable, uk } from "../i18n";
import { OP } from "../permissions";
import type { Catalog, Order, OrderItem, Problem } from "../types";
import { History, stamp } from "./History";
import { CorrectionEditor } from "./CorrectionEditor";
import { stepOfField } from "./OrderSteps";
import { PaidBadge } from "./PaidBadge";
import { PaymentPanel } from "./PaymentPanel";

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
              className="w-full rounded-control border border-border bg-surface px-3 py-2 text-[0.9375rem] text-text-main focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-primary"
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

/** A tighter card section for the read-only order card. */
function CompactSection({ id, title, children }: { id: string; title: string; children: ReactNode }) {
  return (
    <section aria-labelledby={`${id}-title`} className="space-y-2 rounded-card border border-border bg-surface p-4">
      <h2 id={`${id}-title`} className="text-lg font-semibold text-text-main">
        {title}
      </h2>
      {children}
    </section>
  );
}

/** One goods line with its tick (for those who prepare goods) and its deadline. */
export function PrepLine({ item, canTick, busy, onTick }: { item: OrderItem; canTick: boolean; busy: boolean; onTick: (prepared: boolean) => void }) {
  const done = item.prepared_at > 0;
  return (
    // Two rows on every width: the line with its tick, then its meta, so a phone never squeezes the name.
    <li className="py-1">
      <label className={cn("flex min-h-touch items-center gap-3", canTick && "cursor-pointer")}>
        <input
          type="checkbox"
          className="h-5 w-5 shrink-0 accent-(--primary)"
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
    [c.certificate, [d.certificate, d.certificate_issuer].filter(Boolean).join(", ")],
    [c.deathCause, d.death_cause],
    [c.contact, d.contact],
    [c.contactReserve, d.contact_reserve],
    [c.address, d.address],
    [c.cemetery, grave],
    [c.burial_time, d.burial_time],
    [c.arrival, [d.service_address, d.service_time].filter(Boolean).join(", ")],
    [c.marker, d.marker],
    [c.ribbons, d.ribbons.join(" · ")],
    [c.other, d.other],
    [c.payment, paid],
  ];
  return (
    <CompactSection id="contract" title={c.summary}>
      <dl className="grid grid-cols-[minmax(0,7.5rem)_1fr] gap-x-4 gap-y-1.5 text-sm">
        {rows
          .filter(([, v]) => v)
          .map(([k, v]) => (
            <div key={k} className="contents">
              <dt className="text-text-muted">{k}</dt>
              <dd className="whitespace-pre-line wrap-break-word text-text-main">{v}</dd>
            </div>
          ))}
      </dl>
    </CompactSection>
  );
}

export function PlacedOrder({ order, catalog, onChange }: { order: Order; catalog: Catalog | undefined; onChange: (o: Order) => void }) {
  const { can } = useAuth();
  const qc = useQueryClient();
  const [notice, setNotice] = useState<NoticeMessage | null>(null);
  const [asking, setAsking] = useState<"correction" | "cancel" | null>(null);
  // null: the hall, cars or empty fields are being added, which needs no reason.
  const [reason, setReason] = useState<string | null>("");
  const [firstStep, setFirstStep] = useState(0);
  const confirm = useConfirm();
  const [form, setForm] = useState<OrderForm | null>(null);
  // Booking again: the transport is sent even when nothing in it is changed.
  const [rebook, setRebook] = useState(false);
  const [problems, setProblems] = useState<Problem[]>([]);
  const [busy, setBusy] = useState(false);
  const [ticking, setTicking] = useState(0);
  const [paying, setPaying] = useState(false);
  const [historyOpen, setHistoryOpen] = useState(false);

  const editable = order.status === "placed" && order.mine && can(OP.create);
  const canTick = order.status === "placed" && order.mine && can(OP.prepare);
  const canPay = order.status === "placed" && order.mine && can(OP.create);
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
        ...(reason === null ? {} : { reason }),
        ...(rebook ? { rebook: true } : {}),
      });
      setForm(null);
      changed(o, reason === null ? t.filled : t.corrected);
    } catch (err) {
      const ps = problemsOf(err, form.booking.same_car);
      setProblems(ps);
      // Problems are listed by the form itself; the notice is for the rest.
      setNotice(ps.length > 0 ? null : { kind: "err", text: (err as Error).message });
      if (errorCode(err).startsWith("busy")) void availability.refetch();
      if (errorCode(err) === "revision_conflict") {
        const fresh = await ordersApi.order(order.id);
        onChange(fresh);
        setForm(formFromOrder(fresh));
      }
    } finally {
      setBusy(false);
    }
  };

  const edit = (why: string | null, step = 0, again = false) => {
    setReason(why);
    setFirstStep(step);
    setRebook(again);
    setProblems([]);
    setNotice(null);
    setForm(formFromOrder(order));
  };

  const settle = () =>
    confirm.ask({
      title: t.settleTitle,
      description: t.settleText,
      actionLabel: t.settle,
      variant: "primary",
      onConfirm: () =>
        void ordersApi
          .settle(order.id)
          .then((o) => changed(o, t.settled))
          .catch((err: Error) => setNotice({ kind: "err", text: err.message })),
    });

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
    return (
      <CorrectionEditor
        form={form}
        update={(change) => {
          setProblems([]);
          setForm((f) => (f ? change(f) : f));
        }}
        firstStep={firstStep}
        catalog={catalog}
        availability={availability.data}
        problems={problems}
        reason={reason}
        notice={notice}
        onDismiss={() => setNotice(null)}
        busy={busy}
        onSave={saveCorrection}
        onCancel={() => setForm(null)}
      />
    );
  }

  const goods = order.items.filter((i) => i.kind !== "service");
  const services = order.items.filter((i) => i.kind === "service");
  const tr = order.transport;
  const overdue = goods.filter((i) => i.overdue && i.prepared_at === 0).length;
  const d = order.details;
  const place = tr?.ritual ?? order.reservation;
  const hall = place ? `${place.name} · ${place.start}–${place.end}` : "";
  const glance: [string, ReactNode][] = [
    [t.ritual, hall],
    [t.contract.cemetery, d.cemetery],
    [t.total, <span className="figure font-semibold">{formatCurrency(order.sum_cents)}</span>],
    [t.contract.payment, order.status === "placed" && <PaidBadge order={order} />],
    [
      t.prepShort,
      goods.length > 0 && (
        <span className="figure">
          {order.prepared_count}/{order.goods_count}
          {overdue > 0 && <span className="ml-2 rounded-control bg-destructive/10 px-2 py-0.5 font-sans text-xs font-medium text-destructive">{t.overdueCount(overdue)}</span>}
        </span>
      ),
    ],
    [t.transportStatus, tr?.status_label ?? ""],
  ];

  return (
    <div className="space-y-3">
      <Notice message={notice} onDismiss={() => setNotice(null)} dismissLabel={uk.common.close} />
      {order.status === "cancelled" && (
        <p role="status" className="rounded-card border border-destructive/40 bg-destructive/5 p-4 text-sm font-medium text-destructive">
          {t.cancelledBanner}
        </p>
      )}

      {tr?.needs_action && (
        <div role="alert" className="space-y-3 rounded-card border border-attention/50 bg-attention-soft p-4 text-sm">
          <div className="space-y-1">
            <p className="flex items-center gap-2 text-base font-semibold text-attention">
              <AlertTriangle className="h-5 w-5 shrink-0" aria-hidden="true" />
              {tr.status === "rejected" ? t.transportRejected : t.transportLostCar}
            </p>
            {tr.note && <p className="whitespace-pre-line text-text-main">{tr.note}</p>}
            <p className="text-text-muted">{t.needsActionHint}</p>
          </div>
          {editable && (
            <Button
              type="button"
              onClick={() => edit(tr.status === "rejected" ? t.rebookRejected : t.rebookLostCar, stepOfField("booking"), true)}
            >
              <CarFront className="h-4 w-4" aria-hidden="true" />
              {t.rebook}
            </Button>
          )}
        </div>
      )}

      {order.short && (
        <section aria-labelledby="fill-title" className="space-y-3 rounded-card border border-attention/50 bg-attention-soft p-4 text-sm">
          <div className="space-y-1">
            <h2 id="fill-title" className="text-base font-semibold text-attention">
              {t.fillTitle(order.problems.length)}
            </h2>
            <p className="text-text-main">{t.fillHint}</p>
          </div>
          <ul>
            {order.problems.map((p, i) => (
              <li key={i} className="border-t border-attention/20">
                {editable ? (
                  <button
                    type="button"
                    onClick={() => {
                      edit(null, stepOfField(p.field));
                      goToField(p.field);
                    }}
                    className="flex min-h-touch w-full items-center gap-2 text-left text-text-main underline-offset-2 hover:underline focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-primary"
                  >
                    <Circle className="h-4 w-4 shrink-0 text-attention" aria-hidden="true" />
                    {p.message}
                  </button>
                ) : (
                  <p className="flex min-h-touch items-center gap-2">
                    <Circle className="h-4 w-4 shrink-0 text-attention" aria-hidden="true" />
                    {p.message}
                  </p>
                )}
              </li>
            ))}
          </ul>
          {editable && (
            <div className="flex flex-wrap gap-2">
              <Button type="button" onClick={() => edit(null, order.problems.length > 0 ? stepOfField(order.problems[0].field) : 0)}>
                <PencilLine className="h-4 w-4" aria-hidden="true" />
                {t.fill}
              </Button>
              <Button type="button" variant="ghost" onClick={settle}>
                {t.settle}
              </Button>
            </div>
          )}
        </section>
      )}

      <section aria-labelledby="summary-title" className="rounded-card border border-border bg-surface p-4">
        <h2 id="summary-title" className="text-lg font-semibold text-text-main">
          {formatDayReadable(order.service_date)}
          {order.military && <span className="ml-2 align-middle font-sans text-xs font-medium text-text-muted">· {t.military.toLowerCase()}</span>}
        </h2>
        <dl className="mt-2 grid grid-cols-[minmax(0,7.5rem)_1fr] gap-x-4 gap-y-1.5 text-sm">
          {glance
            .filter(([, v]) => v)
            .map(([k, v]) => (
              <div key={k} className="contents">
                <dt className="text-text-muted">{k}</dt>
                <dd className="min-w-0 wrap-break-word text-text-main">{v}</dd>
              </div>
            ))}
        </dl>
        {order.notes && <p className="mt-2 whitespace-pre-line text-sm text-text-main">{order.notes}</p>}
        {order.placed_at > 0 && (
          <p className="mt-2 text-xs text-text-muted">
            {t.status[order.status]}: {t.placedAt(order.created_by, stamp(order.placed_at))}
          </p>
        )}
      </section>

      <div className="grid grid-cols-2 gap-2 sm:flex sm:flex-wrap sm:items-center">
        {editable && (
          <Button type="button" className="max-sm:px-2" onClick={() => setAsking("correction")}>
            <PencilLine className="h-4 w-4" aria-hidden="true" />
            {t.correction}
          </Button>
        )}
        {canPay && (
          <Button type="button" variant="outline" className="max-sm:px-2" aria-expanded={paying} onClick={() => setPaying((v) => !v)}>
            <Wallet className="h-4 w-4" aria-hidden="true" />
            {d.payment ? t.payChange : t.payNow}
          </Button>
        )}
        <Link to={`/print/order/${order.id}`} className={cn(buttonClass("outline"), "max-sm:px-2", editable === canPay && "max-sm:col-span-2")}>
          <Printer className="h-4 w-4" aria-hidden="true" />
          {t.print}
        </Link>
        {editable && (
          <Button type="button" variant="ghost" className="text-destructive hover:text-destructive max-sm:col-span-2 sm:ml-auto" onClick={() => setAsking("cancel")}>
            <Ban className="h-4 w-4" aria-hidden="true" />
            {t.cancelOrder}
          </Button>
        )}
      </div>

      {canPay && paying && (
        <PaymentPanel
          key={order.revision}
          order={order}
          onClose={() => setPaying(false)}
          onSaved={(o) => changed(o, t.paySaved(o.details.payment !== ""))}
          onError={(text) => setNotice({ kind: "err", text })}
        />
      )}

      <ContractSummary order={order} />

      {tr && (tr.delivery || tr.carriers || tr.changes.length > 0) && (
        <CompactSection id="transport" title={t.transport}>
          <dl className="grid grid-cols-[minmax(0,7.5rem)_1fr] gap-x-4 gap-y-1.5 text-sm">
            {tr.delivery && (
              <>
                <dt className="text-text-muted">{t.delivery}</dt>
                <dd className="min-w-0 wrap-break-word text-text-main">
                  <span className="figure">
                    {tr.delivery.start}–{tr.delivery.end}
                  </span>{" "}
                  · {[tr.delivery.from, tr.delivery.to].filter(Boolean).join(" → ")} · {tr.delivery.plate || "—"}
                </dd>
              </>
            )}
            {tr.carriers && (
              <>
                <dt className="text-text-muted">{t.carriers}</dt>
                <dd className="min-w-0 wrap-break-word text-text-main">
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
        </CompactSection>
      )}

      {goods.length > 0 && (
        <CompactSection id="prep" title={t.preparation(order.prepared_count, order.goods_count)}>
          <ul className="divide-y divide-border">
            {goods.map((it) => (
              <PrepLine key={it.id} item={it} canTick={canTick} busy={ticking === it.id} onTick={(p) => void tick(it, p)} />
            ))}
          </ul>
        </CompactSection>
      )}

      {services.length > 0 && (
        <CompactSection id="services-list" title={t.services}>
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
          <p className="figure text-xs text-text-muted">
            {t.goodsSum} {formatCurrency(order.goods_sum_cents)} · {t.servicesSum} {formatCurrency(order.services_sum_cents)}
          </p>
        </CompactSection>
      )}

      {order.history && order.history.length > 0 && (
        <section aria-labelledby="history-title" className="rounded-card border border-border bg-surface">
          <h2 id="history-title" className="m-0">
            <button
              type="button"
              aria-expanded={historyOpen}
              aria-controls="history-body"
              onClick={() => setHistoryOpen((v) => !v)}
              className="flex min-h-[48px] w-full items-center justify-between gap-3 rounded-card px-4 text-left text-lg font-semibold text-text-main focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-primary"
            >
              <span>
                {t.history} <span className="figure font-sans text-sm font-normal text-text-muted">{order.history.length}</span>
              </span>
              <ChevronDown className={cn("h-5 w-5 shrink-0 text-text-muted transition-transform", historyOpen && "rotate-180")} aria-hidden="true" />
            </button>
          </h2>
          <AnimatedCollapse open={historyOpen}>
            <div id="history-body" className="px-4 pb-4">
              <History events={order.history} />
            </div>
          </AnimatedCollapse>
        </section>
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
          edit(why);
          setAsking(null);
        }}
      />
      {confirm.dialog}
    </div>
  );
}
