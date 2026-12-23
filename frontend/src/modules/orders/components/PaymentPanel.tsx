/**
 * «Внести оплату»: the cashier's (and the desk's) one-step payment record on a placed order, in any transport status.
 * Only the «Оплата» fields travel; the order, its goods and its booking are not touched (POST /orders/{id}/payment).
 */

import { useState } from "react";
import { Wallet } from "lucide-react";
import { Button } from "@/ui/Button";
import { DayPicker } from "@/ui/DayPicker";
import { Input } from "@/ui/Input";
import { cn } from "@/ui/utils";
import { ordersApi } from "../api";
import { uk } from "../i18n";
import type { Order } from "../types";

const t = uk.orders;
const c = uk.orders.contract;

export function PaymentPanel({
  order,
  onSaved,
  onError,
}: {
  order: Order;
  onSaved: (o: Order) => void;
  onError: (message: string) => void;
}) {
  const d = order.details;
  const [open, setOpen] = useState(false);
  const [payment, setPayment] = useState<string>(d.payment);
  const [no, setNo] = useState(d.receipt_no);
  const [date, setDate] = useState(d.receipt_date);
  const [busy, setBusy] = useState(false);

  if (!open) {
    return (
      <Button type="button" variant="outline" onClick={() => setOpen(true)}>
        <Wallet className="h-4 w-4" aria-hidden="true" />
        {t.payNow}
      </Button>
    );
  }
  const save = async () => {
    setBusy(true);
    try {
      const o = await ordersApi.pay(order.id, {
        payment,
        receipt_no: payment === "cash" ? no : "",
        receipt_date: payment === "cash" ? date || order.service_date : "",
      });
      setOpen(false);
      onSaved(o);
    } catch (err) {
      onError((err as Error).message);
    } finally {
      setBusy(false);
    }
  };
  return (
    <section
      aria-labelledby="pay-title"
      className="space-y-3 rounded-card border border-border bg-surface p-4"
    >
      <h2 id="pay-title" className="text-lg font-semibold text-text-main">
        {c.payment}
      </h2>
      <p className="text-sm text-text-muted">{t.payHint}</p>
      <fieldset>
        <legend className="mb-1.5 text-sm font-medium text-text-main">
          {c.paymentHow}
        </legend>
        <div className="flex flex-wrap gap-2">
          {(["", "cash", "cashless"] as const).map((p) => (
            <label
              key={p || "none"}
              className={cn(
                "inline-flex min-h-[44px] cursor-pointer items-center gap-2 rounded-control border px-3 text-sm",
                payment === p
                  ? "border-primary bg-primary-soft text-text-main"
                  : "border-border bg-surface text-text-main",
              )}
            >
              <input
                type="radio"
                name="pay-kind"
                className="accent-[var(--primary)]"
                checked={payment === p}
                onChange={() => setPayment(p)}
              />
              {c.paymentKinds[p || "none"]}
            </label>
          ))}
        </div>
      </fieldset>
      {payment === "cash" && (
        <div className="grid gap-4 sm:grid-cols-3">
          <label className="block">
            <span className="mb-1.5 block text-sm font-medium text-text-main">
              {c.receiptNo}
            </span>
            <Input
              value={no}
              maxLength={50}
              onChange={(e) => setNo(e.target.value)}
            />
          </label>
          <div className="sm:col-span-2">
            <span className="mb-1.5 block text-sm font-medium text-text-main">
              {c.receiptDate}
            </span>
            <DayPicker
              compact
              value={date || order.service_date}
              onChange={setDate}
              labels={{
                previous: c.receiptDate,
                next: c.receiptDate,
                day: c.receiptDate,
              }}
            />
          </div>
        </div>
      )}
      <div className="flex gap-2">
        <Button type="button" onClick={() => void save()} isLoading={busy}>
          {t.paySave}
        </Button>
        <Button type="button" variant="ghost" onClick={() => setOpen(false)}>
          {uk.common.cancel}
        </Button>
      </div>
    </section>
  );
}
