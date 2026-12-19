/**
 * The order form's sections, shared by a draft (autosaved) and «Коригування» (saved in one step):
 * the contract's general fields (ContractFields), «Обряд і транспорт» with the hold slot, «Товари»,
 * «Послуги».
 */

import type { ReactNode } from "react";
import type { OrderForm } from "../draft";
import { uk } from "../i18n";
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
  return (
    <div className="space-y-6">
      <ContractFields part="people" form={form} update={update} problems={problems} availability={availability} disabled={disabled} />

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

      <ContractFields part="paper" form={form} update={update} problems={problems} availability={availability} disabled={disabled} />
    </div>
  );
}
