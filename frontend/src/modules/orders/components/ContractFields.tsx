/**
 * The general fields of the owner's contract form («Договір-замовлення на організацію та проведення поховання»):
 * the customer and the deceased, the grave, where goods and cars come (пп. 3–5), the inscriptions (пп. 6–7),
 * other obligations (п. 8) and the payment. Times and addresses left empty are taken from the booking on print.
 */

import type { ReactNode } from "react";
import { ChevronDown, Plus, X } from "lucide-react";
import { Button } from "@/ui/Button";
import { DayPicker } from "@/ui/DayPicker";
import { Input } from "@/ui/Input";
import { TimeField } from "@/ui/TimeField";
import { Select } from "@/ui/Select";
import { cn } from "@/ui/utils";
import { problemFor, withCemetery, type OrderForm } from "../draft";
import { uk } from "../i18n";
import type { Availability, Details, Problem } from "../types";
import { signerInitials } from "../signer";
import { Section } from "./Section";
import { useAuth } from "@/platform/auth/AuthContext";

const t = uk.orders.contract;
const o = uk.orders;

type Update = (change: (f: OrderForm) => OrderForm, mode?: "text" | "now") => void;

const areaClass =
  "w-full rounded-control border border-border bg-surface px-3 py-2 text-[0.9375rem] text-text-main focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-primary disabled:opacity-60";

export function Field({
  label,
  hint,
  error,
  required,
  className,
  children,
}: {
  label: string;
  hint?: string;
  error?: string;
  required?: boolean;
  className?: string;
  children: ReactNode;
}) {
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

/** The cemetery, one of the registered ones; the order keeps one that is no longer in the list. */
export function CemeterySelect({ form, update, problems, availability }: { form: OrderForm; update: Update; problems: Problem[]; availability?: Availability }) {
  const d = form.details;
  const cemeteries = (availability?.places ?? []).filter((p) => p.kind === "cemetery");
  return (
    <Select
      id="field-cemetery"
      value={d.cemetery_id || ""}
      onChange={(e) => update((f) => withCemetery(f, Number(e.target.value) || 0, cemeteries), "now")}
      aria-invalid={Boolean(problemFor(problems, "details.cemetery_id"))}
    >
      <option value="">{t.cemeteryNone}</option>
      {d.cemetery_id > 0 && !cemeteries.some((p) => p.id === d.cemetery_id) && <option value={d.cemetery_id}>{d.cemetery}</option>}
      {cemeteries.map((p) => (
        <option key={p.id} value={p.id}>
          {p.address ? `${p.name} — ${p.address}` : p.name}
        </option>
      ))}
    </Select>
  );
}

export function ContractFields({
  form,
  update,
  problems,
  availability,
  nextNumber,
  disabled,
  placed,
  part,
}: {
  form: OrderForm;
  update: Update;
  problems: Problem[];
  availability?: Availability;
  /** The number an order without one gets when it is placed; "" when numbers are typed by hand. */
  nextNumber?: string;
  disabled?: boolean;
  /** A placed order (a correction): who signs is already fixed. */
  placed?: boolean;
  /**
   * "people": who signs and who is buried; "burial": the cemetery, the hour and where the organiser comes; "paper": the
   * parts a contract is valid without.
   */
  part: "people" | "burial" | "paper";
}) {
  const d = form.details;
  const { session } = useAuth();
  // Who signs for the executor is set by the server at «Готово»: the placing employee's name, fixed from then on.
  const signer = d.signer || (placed ? "—" : t.signerWillBe(signerInitials(session?.full_name || session?.login || "")));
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
    <TimeField id={`field-${key}`} value={d[key]} disabled={disabled} aria-label={t[key]} onChange={(v) => set({ [key]: v } as Partial<Details>)} />
  );

  const people = (
    <Section id="general" title={t.parties}>
      <div className="grid gap-4 sm:grid-cols-2">
        <Field label={t.customer} required error={problemFor(problems, "details.customer")} className="sm:col-span-2">
          <Input id="field-customer" {...text("customer", 200)} aria-required="true" />
        </Field>
        <Field label={o.deceased} required error={problemFor(problems, "deceased")} className="sm:col-span-2">
          <Input
            id="field-deceased"
            value={form.deceased}
            maxLength={200}
            disabled={disabled}
            aria-invalid={Boolean(problemFor(problems, "deceased"))}
            aria-required="true"
            onChange={(e) => update((f) => ({ ...f, deceased: e.target.value }), "text")}
          />
        </Field>
        <Field label={t.certificate} required hint={t.certificateHint} error={problemFor(problems, "details.certificate")}>
          <Input id="field-certificate" {...text("certificate", 300)} aria-required="true" />
        </Field>
        <Field label={t.certificateIssuer}>
          <Input {...text("certificate_issuer", 200)} />
        </Field>
        <fieldset className="grid gap-4 border-t border-border pt-4 sm:col-span-2 sm:grid-cols-2">
          <legend className="float-left mb-1 w-full text-sm text-text-muted sm:col-span-2">{t.deskOnly}</legend>
          <Field label={t.deathCause} className="sm:col-span-2">
            <Input {...text("death_cause", 300)} />
          </Field>
          <Field label={t.contact}>
            <Input {...text("contact", 100)} autoComplete="off" />
          </Field>
          <Field label={t.contactReserve} hint={t.contactReserveHint}>
            <Input {...text("contact_reserve", 100)} autoComplete="off" />
          </Field>
          <Field label={t.address} className="sm:col-span-2">
            <Input {...text("address", 300)} autoComplete="off" />
          </Field>
        </fieldset>
        <hr className="border-border sm:col-span-2" />
        <Field label={t.contractNo} required={!nextNumber} hint={nextNumber && !d.contract_no ? t.contractNoAuto(nextNumber) : t.contractNoHint} error={problemFor(problems, "details.contract_no")}>
          <Input id="field-contract_no" {...text("contract_no", 20)} />
        </Field>
        <div>
          <p className="mb-1.5 text-sm font-medium text-text-main">{t.signer}</p>
          <p className="min-h-touch py-2.5 text-text-main">{signer}</p>
          <p className="mt-1 text-xs text-text-muted">{t.signerHint}</p>
        </div>
        <label className="flex min-h-touch items-center gap-2 text-sm text-text-main sm:col-span-2">
          <input
            type="checkbox"
            className="h-5 w-5 accent-(--primary)"
            checked={form.military}
            disabled={disabled}
            onChange={(e) => update((f) => ({ ...f, military: e.target.checked }))}
          />
          <span>{o.military}</span>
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
  );
  if (part === "people") return people;

  const cremation = form.booking.carriers?.final_kind === "cremation";
  const hall = Boolean(form.booking.ritual?.place_id);
  if (part === "burial")
    return (
      <div className="grid gap-4 sm:grid-cols-[1fr_11rem]">
        <Field label={t.cemetery} required={!cremation} hint={o.burialHint} error={problemFor(problems, "details.cemetery_id")}>
          {disabled ? (
            <p className="min-h-touch py-2.5 text-text-main">{d.cemetery || "—"}</p>
          ) : (
            <CemeterySelect form={form} update={update} problems={problems} availability={availability} />
          )}
        </Field>
        <Field label={t.burial_time} required={!cremation} error={problemFor(problems, "details.burial_time")}>
          {time("burial_time")}
        </Field>
        <Field label={t.service_address} required={!hall} hint={hall ? t.fromRitual : t.serviceHint} error={problemFor(problems, "details.service_address")}>
          <Input id="field-service_address" {...text("service_address", 300, { list: "orders-arrivals" })} />
          <datalist id="orders-arrivals">
            {(availability?.places ?? [])
              .filter((p) => p.kind !== "cemetery")
              .map((p) => (
                <option key={p.id} value={p.name} />
              ))}
          </datalist>
        </Field>
        <Field label={t.service_time} hint={hall ? undefined : t.serviceTimeHint} error={problemFor(problems, "details.service_time")}>
          {time("service_time")}
        </Field>
      </div>
    );

  // Points 3–4 come from the booking when left empty: folded away unless something is filled in.
  const arrivalsFilled = Boolean(d.goods_address || d.goods_time || d.body_address || d.body_time);
  return (
    <>
      <Section id="grave" title={t.grave}>
        <div className="grid grid-cols-3 gap-3 sm:grid-cols-4 sm:gap-4">
          <Field label={t.street} hint={d.cemetery_address ? t.streetFromCemetery(d.cemetery_address) : undefined} className="col-span-3 sm:col-span-4">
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
          <Field label={t.graveSize} hint={t.graveSizeHint} className="col-span-3 sm:col-span-1">
            <Input {...text("grave_size", 100, { list: "orders-grave-sizes" })} />
          </Field>
          <Field label={t.burialKind} hint={t.burialKindHint} className="col-span-3">
            <Input {...text("burial_kind", 200, { list: "orders-burial-kinds" })} />
          </Field>
          <datalist id="orders-grave-sizes">
            {t.graveSizes.map((v) => (
              <option key={v} value={v} />
            ))}
          </datalist>
          <datalist id="orders-burial-kinds">
            {t.burialKinds.map((v) => (
              <option key={v} value={v} />
            ))}
          </datalist>
        </div>
      </Section>

      <details className="group rounded-card border border-border bg-surface" open={arrivalsFilled}>
        <summary className="flex min-h-[48px] cursor-pointer list-none items-start justify-between gap-3 p-4 sm:p-5">
          <span>
            <span className="block text-lg font-semibold text-text-main">{t.arrivals}</span>
            <span className="mt-1 block text-sm text-text-muted">{t.arrivalsHint}</span>
          </span>
          <ChevronDown className="mt-1 h-5 w-5 shrink-0 text-text-muted transition-transform group-open:rotate-180" aria-hidden="true" />
        </summary>
        <div className="border-t border-border p-4 sm:p-5">
          <div className="grid gap-4 sm:grid-cols-[1fr_8rem]">
            <Field label={t.goods_address}>
              <Input {...text("goods_address", 300)} />
            </Field>
            <Field label={t.goods_time}>{time("goods_time")}</Field>
            <Field label={t.body_address} hint={t.fromDelivery}>
              <Input {...text("body_address", 300)} />
            </Field>
            <Field label={t.body_time}>{time("body_time")}</Field>
          </div>
        </div>
      </details>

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
                  onChange={(e) =>
                    set({
                      ribbons: d.ribbons.map((x, j) => (j === i ? e.target.value : x)),
                    })
                  }
                  className={areaClass}
                />
                {!disabled && (
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon"
                    aria-label={t.removeRibbon(i + 1)}
                    onClick={() => set({ ribbons: d.ribbons.filter((_, j) => j !== i) }, "now")}
                  >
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
                    "inline-flex min-h-touch cursor-pointer items-center gap-2 rounded-control border px-3 text-sm",
                    d.payment === p ? "border-primary bg-primary-soft text-text-main" : "border-border bg-surface text-text-main",
                  )}
                >
                  <input
                    type="radio"
                    name="payment"
                    className="accent-(--primary)"
                    checked={d.payment === p}
                    disabled={disabled}
                    onChange={() => set({ payment: p }, "now")}
                  />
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
                  labels={{
                    previous: t.receiptDate,
                    next: t.receiptDate,
                    day: t.receiptDate,
                  }}
                />
              </div>
            </>
          )}
        </div>
      </Section>
    </>
  );
}
