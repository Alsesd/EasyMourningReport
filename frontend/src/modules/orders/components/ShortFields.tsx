/**
 * The short order: the date, the cemetery, the goods and the services on one page. It edits the same form as the full
 * one, so switching between them loses nothing.
 */

import type { ReactNode } from "react";
import { DayPicker } from "@/ui/DayPicker";
import { Input } from "@/ui/Input";
import { TimeField } from "@/ui/TimeField";
import { problemFor, type OrderForm } from "../draft";
import { uk } from "../i18n";
import type { Availability, Catalog, Details, Problem } from "../types";
import { CemeterySelect, Field } from "./ContractFields";
import { ItemsSection } from "./ItemsSection";
import { Section } from "./Section";

const t = uk.orders;

export function ShortFields({
  form,
  update,
  catalog,
  availability,
  problems,
  holdSlot,
  reserved,
}: {
  form: OrderForm;
  update: (change: (f: OrderForm) => OrderForm, mode?: "text" | "now") => void;
  catalog: Catalog | undefined;
  availability: Availability | undefined;
  problems: Problem[];
  holdSlot?: ReactNode;
  /** The slot is booked ahead: `holdSlot` says what it is. */
  reserved?: boolean;
}) {
  const d = form.details;
  const set = (patch: Partial<Details>) => update((f) => ({ ...f, details: { ...f.details, ...patch } }), "text");
  const ritual = form.booking.ritual;
  const hall = availability?.places.find((p) => p.id === ritual?.place_id)?.name;
  return (
    <div className="flex flex-col gap-6">
      <Section id="short" title={t.shortMain}>
        <div id="field-service_date">
          <span className="mb-1.5 block text-sm font-medium text-text-main">{t.funeralDate}</span>
          <DayPicker strip value={form.service_date} onChange={(day) => update((f) => ({ ...f, service_date: day }))} labels={{ previous: t.funeralDatePrev, next: t.funeralDateNext, day: t.funeralDate }} />
        </div>
        {ritual?.start && (
          <div className="space-y-3">
            {!reserved && <p className="text-sm text-text-main">{t.shortBooked([ritual.start, hall].filter(Boolean).join(", "))}</p>}
            {holdSlot}
          </div>
        )}
        <div className="grid gap-4 sm:grid-cols-[1fr_11rem]">
          <Field label={t.contract.cemetery} required hint={t.shortCremation} error={problemFor(problems, "details.cemetery_id")}>
            <CemeterySelect form={form} update={update} problems={problems} availability={availability} />
          </Field>
          <Field label={t.contract.burial_time} error={problemFor(problems, "details.burial_time")}>
            <TimeField value={d.burial_time} aria-label={t.contract.burial_time} onChange={(v) => set({ burial_time: v })} />
          </Field>
          <Field label={t.shortFor} hint={t.shortForHint} error={problemFor(problems, "deceased")}>
            <Input id="field-deceased" value={form.deceased} maxLength={200} onChange={(e) => update((f) => ({ ...f, deceased: e.target.value }), "text")} />
          </Field>
          <Field label={t.contract.contractNo} hint={catalog?.next_number ? t.contract.contractNoAuto(catalog.next_number) : undefined} error={problemFor(problems, "details.contract_no")}>
            <Input id="field-contract_no" value={d.contract_no} maxLength={20} aria-invalid={Boolean(problemFor(problems, "details.contract_no"))} onChange={(e) => set({ contract_no: e.target.value })} />
          </Field>
        </div>
      </Section>
      <Section id="goods" title={t.goods}>
        <ItemsSection kind="goods" form={form} update={update} catalog={catalog?.goods ?? []} problems={problems} />
      </Section>
      <Section id="services" title={t.services}>
        <ItemsSection kind="service" form={form} update={update} catalog={catalog?.services ?? []} problems={problems} />
      </Section>
    </div>
  );
}
