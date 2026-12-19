/**
 * The order form's sections, shared by a draft (autosaved) and «Коригування» (saved in one step):
 * «Загальні відомості» (a placeholder until the owner's form), «Обряд і транспорт» with the hold slot, «Товари»,
 * «Послуги».
 */

import type { ReactNode } from "react";
import { DayPicker } from "@/ui/DayPicker";
import { Input } from "@/ui/Input";
import { problemFor, type OrderForm } from "../draft";
import { uk } from "../i18n";
import type { Availability, Catalog, Problem } from "../types";
import { BookingSection } from "./BookingSection";
import { ItemsSection } from "./ItemsSection";

const t = uk.orders;

type Update = (change: (f: OrderForm) => OrderForm, mode?: "text" | "now") => void;

export function Section({ id, title, hint, children }: { id: string; title: string; hint?: string; children: ReactNode }) {
  return (
    <section aria-labelledby={`${id}-title`} className="space-y-4 rounded-card border border-border bg-surface p-4 sm:p-5">
      <div>
        <h2 id={`${id}-title`} className="font-serif text-lg font-semibold text-text-main">
          {title}
        </h2>
        {hint && <p className="mt-1 text-sm text-text-muted">{hint}</p>}
      </div>
      {children}
    </section>
  );
}

export function OrderFields({
  form,
  update,
  catalog,
  availability,
  problems,
  holdSlot,
  disabled,
}: {
  form: OrderForm;
  update: Update;
  catalog: Catalog | undefined;
  availability: Availability | undefined;
  problems: Problem[];
  holdSlot?: ReactNode;
  disabled?: boolean;
}) {
  const deceasedError = problemFor(problems, "deceased");
  return (
    <div className="space-y-6">
      <Section id="general" title={t.general} hint={t.generalHint}>
        <div className="grid gap-4 sm:grid-cols-2">
          <label className="block sm:col-span-2">
            <span className="mb-1.5 block text-sm font-medium text-text-main">
              {t.deceased}
              <span aria-hidden="true" className="ml-0.5 text-destructive">
                *
              </span>
            </span>
            <Input
              value={form.deceased}
              maxLength={200}
              disabled={disabled}
              aria-invalid={Boolean(deceasedError)}
              aria-required="true"
              onChange={(e) => update((f) => ({ ...f, deceased: e.target.value }), "text")}
            />
            {deceasedError && <span className="mt-1 block text-sm text-destructive">{deceasedError}</span>}
          </label>
          <div>
            <span className="mb-1.5 block text-sm font-medium text-text-main">{t.serviceDate}</span>
            {disabled ? (
              <p className="min-h-[44px] py-2.5 text-text-main">{form.service_date}</p>
            ) : (
              <DayPicker compact value={form.service_date} onChange={(d) => update((f) => ({ ...f, service_date: d }))} labels={{ previous: t.serviceDate, next: t.serviceDate, day: t.serviceDate }} />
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
              {t.military}
              <span className="block text-xs text-text-muted">{t.militaryHint}</span>
            </span>
          </label>
          <label className="block sm:col-span-2">
            <span className="mb-1.5 block text-sm font-medium text-text-main">{t.notes}</span>
            <textarea
              value={form.notes}
              maxLength={1000}
              rows={3}
              disabled={disabled}
              onChange={(e) => update((f) => ({ ...f, notes: e.target.value }), "text")}
              className="w-full rounded-control border border-border bg-surface px-3 py-2 text-[0.9375rem] text-text-main focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
            />
          </label>
        </div>
      </Section>

      <Section id="booking" title={t.ritualSection}>
        {catalog && !catalog.bookings ? (
          <p className="text-sm text-text-muted">{t.noTransport}</p>
        ) : (
          <BookingSection form={form} update={update} availability={availability} problems={problems} disabled={disabled}>
            {holdSlot}
          </BookingSection>
        )}
      </Section>

      <Section id="goods" title={t.goods}>
        <ItemsSection kind="goods" form={form} update={update} catalog={catalog?.goods ?? []} problems={problems} disabled={disabled} />
      </Section>
      <Section id="services" title={t.services}>
        <ItemsSection kind="service" form={form} update={update} catalog={catalog?.services ?? []} problems={problems} disabled={disabled} />
      </Section>
    </div>
  );
}
