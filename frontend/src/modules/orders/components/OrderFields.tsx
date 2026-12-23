/**
 * The order form's sections, shared by a draft (autosaved) and «Коригування» (saved in one step):
 * who (ContractFields), the date and the carrying-out, «Послуги», «Товари», and last what a contract is valid without:
 * «Зал і транспорт» with the hold slot, the grave, the inscriptions, the payment.
 */

import type { ReactNode } from "react";
import type { OrderForm } from "../draft";
import { cn } from "@/ui/utils";
import { formatDayReadable, uk } from "../i18n";
import { DayPicker } from "@/ui/DayPicker";
import type { Availability, Catalog, Problem } from "../types";
import { BookingSection } from "./BookingSection";
import { ContractFields } from "./ContractFields";
import { ItemsSection } from "./ItemsSection";
import { Section } from "./Section";

export { Section };

const t = uk.orders;

type Update = (change: (f: OrderForm) => OrderForm, mode?: "text" | "now") => void;

export function OrderFields({
  form,
  update,
  catalog,
  availability,
  problems,
  holdSlot,
  step,
  disabled,
  placed,
}: {
  form: OrderForm;
  update: Update;
  catalog: Catalog | undefined;
  availability: Availability | undefined;
  problems: Problem[];
  holdSlot?: ReactNode;
  /** Phones: the step (0–3) to show; unset shows everything. From `sm` up the form is always one page. */
  step?: number;
  disabled?: boolean;
  /** A placed order (a correction): who signs is already fixed. */
  placed?: boolean;
}) {
  // On phones one step shows at a time (`step` set); the others stay mounted but hidden, so nothing is lost between steps.
  const pane = (i: number) => cn("flex flex-col gap-6", step !== undefined && step !== i && "hidden sm:flex");
  return (
    <div className="flex flex-col gap-6">
      <div className={pane(0)}>
        <ContractFields part="people" form={form} update={update} problems={problems} availability={availability} nextNumber={catalog?.next_number} disabled={disabled} placed={placed} />
      </div>

      <div className={pane(1)}>
        <Section id="burial" title={t.burialSection}>
          {/* The funeral date comes first: it decides which hall times and cars are free below. */}
          <div id="field-service_date">
            <span className="mb-1.5 block text-sm font-medium text-text-main">{t.funeralDate}</span>
            {disabled ? (
              <p className="min-h-touch py-2.5 text-text-main">{formatDayReadable(form.service_date)}</p>
            ) : (
              <DayPicker strip value={form.service_date} onChange={(day) => update((f) => ({ ...f, service_date: day }))} labels={{ previous: t.funeralDatePrev, next: t.funeralDateNext, day: t.funeralDate }} />
            )}
          </div>
          <ContractFields part="burial" form={form} update={update} problems={problems} availability={availability} disabled={disabled} />
        </Section>
      </div>

      <div className={pane(2)}>
        <Section id="services" title={t.services}>
          <ItemsSection kind="service" form={form} update={update} catalog={catalog?.services ?? []} problems={problems} disabled={disabled} />
        </Section>
        <Section id="goods" title={t.goods}>
          <ItemsSection kind="goods" form={form} update={update} catalog={catalog?.goods ?? []} problems={problems} disabled={disabled} />
        </Section>
      </div>

      <div className={pane(3)}>
        <Section id="booking" title={t.ritualSection} hint={disabled ? undefined : t.transportLater}>
          {catalog && !catalog.bookings ? (
            <p className="text-sm text-text-muted">{t.noTransport}</p>
          ) : (
            <BookingSection form={form} update={update} availability={availability} problems={problems} disabled={disabled}>
              {holdSlot}
            </BookingSection>
          )}
        </Section>
        <ContractFields part="paper" form={form} update={update} problems={problems} availability={availability} disabled={disabled} />
      </div>
    </div>
  );
}
