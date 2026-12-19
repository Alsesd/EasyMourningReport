/**
 * The general fields of the owner's contract form («Договір-замовлення на організацію та проведення поховання»):
 * the customer and the deceased, the grave, where goods and cars come (пп. 3–5), the inscriptions (пп. 6–7),
 * other obligations (п. 8) and the payment. Times and addresses left empty are taken from the booking on print.
 */

import type { ReactNode } from "react";
import { Plus, X } from "lucide-react";
import { Button } from "@/ui/Button";
import { DayPicker } from "@/ui/DayPicker";
import { Input } from "@/ui/Input";
import { TimeField } from "@/ui/TimeField";
import { cn } from "@/ui/utils";
import { problemFor, type OrderForm } from "../draft";
import { uk } from "../i18n";
import type { Details, Problem } from "../types";
import { Section } from "./Section";

const t = uk.orders.contract;
const o = uk.orders;

type Update = (change: (f: OrderForm) => OrderForm, mode?: "text" | "now") => void;

const areaClass =
  "w-full rounded-control border border-border bg-surface px-3 py-2 text-[0.9375rem] text-text-main focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary disabled:opacity-60";

function Field({ label, hint, error, required, className, children }: { label: string; hint?: string; error?: string; required?: boolean; className?: string; children: ReactNode }) {
  return (
    <label className={cn("block", className)}>
      <span className="mb-1.5 block text-sm font-medium text-text-main">
        {label}
        {required && (
          <span aria-hidden="true" className="ml-0.5 text-destructive">
            *
          </span>
        )}
      </span>
      {children}
      {hint && <span className="mt-1 block text-xs text-text-muted">{hint}</span>}
      {error && <span className="mt-1 block text-sm text-destructive">{error}</span>}
    </label>
  );
}

export function ContractFields({ form, update, problems, disabled }: { form: OrderForm; update: Update; problems: Problem[]; disabled?: boolean }) {
  const d = form.details;
  const set = (patch: Partial<Details>, mode: "text" | "now" = "text") => update((f) => ({ ...f, details: { ...f.details, ...patch } }), mode);
  const text = (key: keyof Details, max: number, extra: Record<string, unknown> = {}) => ({
    value: d[key] as string,
    maxLength: max,
    disabled,
    "aria-invalid": Boolean(problemFor(problems, `details.${key}`)),
    onChange: (e: React.ChangeEvent<HTMLInputElement | HTMLTextAreaElement>) => set({ [key]: e.target.value } as Partial<Details>),
    ...extra,
  });
  const time = (key: "burial_time" | "goods_time" | "body_time" | "service_time") => (
    <TimeField value={d[key]} disabled={disabled} aria-label={t[key]} onChange={(v) => set({ [key]: v } as Partial<Details>)} />
  );

  return (
    <>
      <Section id="general" title={t.parties}>
        <div className="grid gap-4 sm:grid-cols-2">
          <Field label={t.customer} required error={problemFor(problems, "details.customer")}>
            <Input {...text("customer", 200)} aria-required="true" />
          </Field>
          <Field label={t.customerPhone} hint={t.customerPhoneHint}>
            <Input {...text("customer_phone", 50)} inputMode="tel" />
          </Field>
          <Field label={o.deceased} required error={problemFor(problems, "deceased")} className="sm:col-span-2">
            <Input
              value={form.deceased}
              maxLength={200}
              disabled={disabled}
              aria-invalid={Boolean(problemFor(problems, "deceased"))}
              aria-required="true"
              onChange={(e) => update((f) => ({ ...f, deceased: e.target.value }), "text")}
            />
          </Field>
          <Field label={t.certificate} hint={t.certificateHint} className="sm:col-span-2">
            <Input {...text("certificate", 300)} />
          </Field>
          <div>
            <span className="mb-1.5 block text-sm font-medium text-text-main">{o.serviceDate}</span>
            {disabled ? (
              <p className="min-h-[44px] py-2.5 text-text-main">{form.service_date}</p>
            ) : (
              <DayPicker compact value={form.service_date} onChange={(day) => update((f) => ({ ...f, service_date: day }))} labels={{ previous: o.serviceDate, next: o.serviceDate, day: o.serviceDate }} />
            )}
          </div>
          <label className="flex min-h-[44px] items-center gap-2 self-end text-sm text-text-main">
            <input
              type="checkbox"
              className="h-5 w-5 accent-[var(--primary)]"
              checked={form.military}
              disabled={disabled}
              onChange={(e) => update((f) => ({ ...f, military: e.target.checked }))}
            />
            <span>
              {o.military}
              <span className="block text-xs text-text-muted">{o.militaryHint}</span>
            </span>
          </label>
          <Field label={o.notes} hint={t.notesHint} className="sm:col-span-2">
            <textarea
              value={form.notes}
              maxLength={1000}
              rows={2}
              disabled={disabled}
              onChange={(e) => update((f) => ({ ...f, notes: e.target.value }), "text")}
              className={areaClass}
            />
          </Field>
        </div>
      </Section>

      <Section id="grave" title={t.grave} hint={t.graveHint}>
        <div className="grid gap-4 sm:grid-cols-4">
          <Field label={t.settlement} className="sm:col-span-2">
            <Input {...text("settlement", 200)} />
          </Field>
          <Field label={t.street} className="sm:col-span-2">
            <Input {...text("street", 200)} />
          </Field>
          <Field label={t.row}>
            <Input {...text("row", 20)} />
          </Field>
          <Field label={t.sector}>
            <Input {...text("sector", 20)} />
          </Field>
          <Field label={t.plot}>
            <Input {...text("plot", 20)} />
          </Field>
          <Field label={t.burial_time} hint={t.fromBooking} error={problemFor(problems, "details.burial_time")}>
            {time("burial_time")}
          </Field>
        </div>
      </Section>

      <Section id="arrivals" title={t.arrivals} hint={t.arrivalsHint}>
        <div className="grid gap-4 sm:grid-cols-[1fr_8rem]">
          <Field label={t.goods_address}>
            <Input {...text("goods_address", 300)} />
          </Field>
          <Field label={t.goods_time}>{time("goods_time")}</Field>
          <Field label={t.body_address} hint={t.fromDelivery}>
            <Input {...text("body_address", 300)} />
          </Field>
          <Field label={t.body_time}>{time("body_time")}</Field>
          <Field label={t.service_address} hint={t.fromRitual}>
            <Input {...text("service_address", 300)} />
          </Field>
          <Field label={t.service_time}>{time("service_time")}</Field>
        </div>
      </Section>

      <Section id="texts" title={t.texts}>
        <Field label={t.marker}>
          <textarea {...text("marker", 1000)} rows={3} className={areaClass} />
        </Field>
        <div>
          <p className="mb-1.5 text-sm font-medium text-text-main">{t.ribbons}</p>
          <ul className="space-y-2">
            {d.ribbons.map((r, i) => (
              <li key={i} className="flex items-start gap-2">
                <span className="figure mt-3 w-6 text-sm text-text-muted">{i + 1}.</span>
                <textarea
                  value={r}
                  rows={2}
                  maxLength={500}
                  disabled={disabled}
                  aria-label={t.ribbonN(i + 1)}
                  onChange={(e) => set({ ribbons: d.ribbons.map((x, j) => (j === i ? e.target.value : x)) })}
                  className={areaClass}
                />
                {!disabled && (
                  <Button type="button" variant="ghost" size="icon" aria-label={t.removeRibbon(i + 1)} onClick={() => set({ ribbons: d.ribbons.filter((_, j) => j !== i) }, "now")}>
                    <X className="h-4 w-4" aria-hidden="true" />
                  </Button>
                )}
              </li>
            ))}
          </ul>
          {!disabled && d.ribbons.length < 10 && (
            <Button type="button" variant="outline" className="mt-2" onClick={() => set({ ribbons: [...d.ribbons, ""] }, "now")}>
              <Plus className="h-4 w-4" aria-hidden="true" />
              {t.addRibbon}
            </Button>
          )}
        </div>
        <Field label={t.other}>
          <textarea {...text("other", 1000)} rows={2} className={areaClass} />
        </Field>
      </Section>

      <Section id="payment" title={t.payment}>
        <div className="grid gap-4 sm:grid-cols-3">
          <fieldset className="sm:col-span-3">
            <legend className="mb-1.5 text-sm font-medium text-text-main">{t.paymentHow}</legend>
            <div className="flex flex-wrap gap-2">
              {(["", "cash", "cashless"] as const).map((p) => (
                <label
                  key={p || "none"}
                  className={cn(
                    "inline-flex min-h-[44px] cursor-pointer items-center gap-2 rounded-control border px-3 text-sm",
                    d.payment === p ? "border-primary bg-primary-soft text-text-main" : "border-border bg-surface text-text-main",
                  )}
                >
                  <input type="radio" name="payment" className="accent-[var(--primary)]" checked={d.payment === p} disabled={disabled} onChange={() => set({ payment: p }, "now")} />
                  {t.paymentKinds[p || "none"]}
                </label>
              ))}
            </div>
          </fieldset>
          {d.payment === "cash" && (
            <>
              <Field label={t.receiptNo}>
                <Input {...text("receipt_no", 50)} />
              </Field>
              <div className="sm:col-span-2">
                <span className="mb-1.5 block text-sm font-medium text-text-main">{t.receiptDate}</span>
                <DayPicker
                  compact
                  value={d.receipt_date || form.service_date}
                  onChange={(day) => set({ receipt_date: day }, "now")}
                  labels={{ previous: t.receiptDate, next: t.receiptDate, day: t.receiptDate }}
                />
              </div>
            </>
          )}
        </div>
      </Section>
    </>
  );
}
