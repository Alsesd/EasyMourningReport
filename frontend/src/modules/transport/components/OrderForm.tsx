/**
 * Create or edit an order: one deceased, one car, a delivery part, an optional farewell ritual, a carriers part.
 * The car is asked once and booked as ONE block from pickup to the cemetery or morgue. The carriers have no time of
 * their own when there is a ritual: they leave right after it, from the ritual place. The final point is a cemetery,
 * or a morgue for cremation, chosen from the dispatcher's list of places.
 *
 * The same form, in `override` mode, is the manual correction dialog: every field plus status, lengths, bearers and
 * a required reason; only shape is checked (the server skips busy and order-of-time checks and logs everything).
 */

import { useToday } from "@/platform/businessDay";
import { useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { AlertTriangle } from "lucide-react";
import { transportApi } from "@/modules/transport/api";
import { transportError } from "@/modules/transport/errors";
import { uk, shiftDay } from "@/modules/transport/i18n";
import {
  DAY,
  RITUAL_MINUTES,
  TRIP_MINUTES,
  carBlock,
  carryStart,
  clock,
  overlaps,
  spansText,
  toMinutes,
  type Span,
} from "@/modules/transport/timesheet";
import {
  blockDraft,
  busyThatDay,
  draftFrom,
  draftProblems,
  lastEnd,
  oneCar,
  overrideProblem,
  sameText,
  toInput,
  toOverrideInput,
  type Draft,
  type FormMode,
  type OverrideExtra,
} from "@/modules/transport/orderDraft";
import { carsQuery } from "@/modules/transport/queries";
import type { Car, Place } from "@/modules/transport/types";
import type { TransportOrderDTO } from "@/platform/api/types";
import { Button } from "@/ui/Button";
import { stickyActions } from "./stickyActions";
import { DayPicker } from "@/ui/DayPicker";
import { Input } from "@/ui/Input";
import { Notice, type NoticeMessage } from "@/ui/Notice";
import { Switch } from "@/ui/Switch";
import { TimeField, isValidTime } from "@/ui/TimeField";
import { CarPicker } from "./CarPicker";
import { Field, SwitchRow, onOff } from "./Field";
import { PlaceSelect } from "./PlaceSelect";
import { StopsEditor } from "./StopsEditor";
import { OrderTiming } from "./StatusPill";
import { QueryError } from "@/ui/QueryError";
import { Select } from "@/ui/Select";
import { cn } from "@/ui/utils";

const t = uk.transport;

function Section({ title, aside, children }: { title: string; aside?: React.ReactNode; children: React.ReactNode }) {
  return (
    <fieldset className="space-y-4 border-t border-border pt-5">
      <div className="flex min-h-[44px] items-center justify-between gap-3">
        <legend className="float-left text-base font-semibold text-text-main">{title}</legend>
        {aside}
      </div>
      {children}
    </fieldset>
  );
}

/**
 * «Того дня авто зайняте: …» / «… вільне», and a warning when the draft's own time runs into it. Nothing while the
 * schedule loads; a muted «could not check» when it failed, never «free».
 */
function BusyHint({
  id,
  busy,
  own,
  busyText,
  freeText,
  loading,
  unknown,
}: {
  id?: string;
  busy: Span[];
  own: Span[];
  busyText: (spans: string) => string;
  freeText: string;
  loading: boolean;
  unknown: boolean;
}) {
  if (unknown) return <p className="text-xs text-text-muted">{t.busyUnknown}</p>;
  if (loading) return null;
  const clash = own.some((o) => busy.some((b) => overlaps(o, b)));
  return (
    <p id={id} className={cn("text-xs", clash ? "font-medium text-attention" : busy.length > 0 ? "text-text-main" : "text-primary")} aria-live="polite">
      {busy.length > 0 ? (
        <>
          {busyText("")}
          <span className="figure">{spansText(busy)}</span>
        </>
      ) : (
        freeText
      )}
      {clash && (
        <span className="mt-0.5 flex items-center gap-1">
          <AlertTriangle className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
          {t.busyClash}
        </span>
      )}
    </p>
  );
}

export function OrderForm({
  day,
  order,
  mode = "desk",
  onSaved,
}: {
  day: string;
  order?: TransportOrderDTO;
  mode?: FormMode;
  onSaved: (message: string, saved: TransportOrderDTO, warnings?: string[]) => void;
}) {
  const fleet = useQuery({ ...carsQuery(mode === "override"), staleTime: 60_000 });
  const places = useQuery({ queryKey: ["transport", "places"], queryFn: () => transportApi.places(), staleTime: 60_000 });
  // Without the lists there is no car or place to choose: say that they failed to load, not that they are empty.
  const failed = [fleet, places].filter((q) => q.isError && !q.data);
  if (failed.length > 0) return <QueryError error={failed[0].error} onRetry={() => failed.forEach((q) => void q.refetch())} />;
  if (!fleet.data || !places.data) return <p className="py-6 text-sm text-text-muted">{uk.common.loading}</p>;
  return <OrderFormBody day={day} order={order} mode={mode} cars={fleet.data.items} places={places.data.items} onSaved={onSaved} />;
}

function OrderFormBody({
  day,
  order,
  mode,
  cars,
  places,
  onSaved,
}: {
  day: string;
  order?: TransportOrderDTO;
  mode: FormMode;
  cars: Car[];
  places: Place[];
  onSaved: (message: string, saved: TransportOrderDTO, warnings?: string[]) => void;
}) {
  const override = mode === "override" && !!order;
  const [draft, setDraft] = useState(() => {
    const d = draftFrom(day, order, cars);
    // Override: a carrying time that only followed the ritual stays empty, so it keeps following it.
    return override && order?.carriers?.time_from_ritual ? { ...d, carriers: { ...d.carriers, time: "" } } : d;
  });
  const initialBearers = order?.carriers?.bearers ?? [];
  const [extra, setExtra] = useState<OverrideExtra>(() => ({
    status: order?.status ?? "submitted",
    ritualMinutes: String(order?.ritual?.minutes ?? RITUAL_MINUTES),
    tripMinutes: String(order?.trip_minutes ?? TRIP_MINUTES),
    bearers: initialBearers.join(", "),
    reason: "",
  }));
  const today = useToday();
  const [message, setMessage] = useState<NoticeMessage | null>(null);
  const [tried, setTried] = useState(false);
  const validDay = /^\d{4}-\d{2}-\d{2}$/.test(draft.service_date);
  const save = useMutation({
    mutationFn: async (): Promise<{ order: TransportOrderDTO; warnings?: string[] }> => {
      if (override) return transportApi.override(order.id, toOverrideInput(draft, extra, initialBearers, cars, places));
      const input = toInput(draft, cars, places);
      return { order: await (order ? transportApi.update(order.id, input) : transportApi.create(input)) };
    },
    onSuccess: (res) => onSaved(override ? t.overrideSaved : order ? t.updated : t.created, res.order, res.warnings),
    onError: (err: Error) => setMessage({ text: transportError(err), kind: "err" }),
  });
  const set = (patch: Partial<Draft>) => setDraft((d) => ({ ...d, ...patch }));
  const setDelivery = (patch: Partial<Draft["delivery"]>) => setDraft((d) => ({ ...d, delivery: { ...d.delivery, ...patch } }));
  const setRitual = (patch: Partial<Draft["ritual"]>) => setDraft((d) => ({ ...d, ritual: { ...d.ritual, ...patch } }));
  const setCarriers = (patch: Partial<Draft["carriers"]>) => setDraft((d) => ({ ...d, carriers: { ...d.carriers, ...patch } }));
  const carriersOwnCar = draft.delivery.on && draft.carriers.on && !draft.sameCar;

  const ritualMinutes = override ? Number(extra.ritualMinutes) || RITUAL_MINUTES : RITUAL_MINUTES;
  const tripMinutes = override ? Number(extra.tripMinutes) || TRIP_MINUTES : TRIP_MINUTES;
  const blocksInput = blockDraft(draft, { ritualMinutes, tripMinutes, explicitCarry: override });
  // The desk's carrying follows the ritual and must start before midnight: a carry at 24:00 or later is never shown
  // as a time or as a car block (draftProblems refuses it with the server's message).
  const carryRaw = carryStart(blocksInput);
  const carryLate = !override && carryRaw !== null && carryRaw >= DAY;
  const carry = carryLate ? null : carryRaw;
  const blocks = carBlock(carryLate ? { ...blocksInput, carriers: { ...blocksInput.carriers, on: false } } : blocksInput);
  const ritualPlace = places.find((p) => p.id === draft.ritual.placeId) ?? null;
  const ritualStart = toMinutes(draft.ritual.time);
  const ritualSpan: Span | null = draft.ritual.on && ritualStart !== null ? { start: ritualStart, end: ritualStart + ritualMinutes } : null;
  const usableCars = (current: number | null) => cars.filter((c) => c.active || override || c.id === current);
  // A draft that runs past midnight is checked against the next day's bookings too, so the schedule covers two days.
  const spillsOver = (lastEnd(blocks) ?? 0) > DAY || (ritualSpan !== null && ritualSpan.end > DAY);
  const scheduleDays = spillsOver ? 2 : 1;
  const schedule = useQuery({
    queryKey: ["transport", "timesheet", draft.service_date, scheduleDays],
    queryFn: () => transportApi.schedule({ from: draft.service_date, days: scheduleDays }),
    enabled: validDay,
    staleTime: 15_000,
  });
  const scheduleUnknown = schedule.isError && !schedule.data;

  // Which draft blocks ride in which car (for the busy warnings under the pickers).
  const mainCarBlocks = blocks.filter((b) => b.part === "route" || b.part === "delivery" || (b.part === "carry" && !carriersOwnCar));
  const ownCarBlocks = blocks.filter((b) => b.part === "carry" && carriersOwnCar);
  const busyCar = (id: number | null, own: Span[]) => (id === null ? [] : busyThatDay(schedule.data, `car:${id}`, draft.service_date, order?.id, lastEnd(own)));
  const summary =
    blocks.length === 0
      ? null
      : blocks.length === 2 && carriersOwnCar && draft.carriersCarId !== draft.carId
        ? t.carWillBeBusyParts(spansText([blocks[0]]), spansText([blocks[1]]))
        : t.carWillBeBusy(spansText(blocks));
  const carriersTimeHint =
    override && draft.ritual.on
      ? `${t.carriersTimeOverrideHint}${carry !== null && draft.carriers.time === "" ? ` ${t.carryAfterRitual(clock(carry))}.` : ""}`
      : draft.delivery.on && oneCar(draft)
        ? t.carriersTimeHint
        : undefined;
  const finalKinds = draft.carriers.finalKind === "cremation" ? (["morgue"] as const) : (["cemetery"] as const);

  return (
    <form
      className="space-y-5"
      noValidate
      onSubmit={(e) => {
        e.preventDefault();
        setTried(true);
        const problems = draftProblems(draft, override ? "override" : "desk");
        const more = override ? overrideProblem(draft, extra) : null;
        if (more) problems.push(more);
        if (problems.length > 0) {
          setMessage({ text: problems.length === 1 ? problems[0] : [t.fixAll, ...problems.map((p) => `• ${p}`)].join("\n"), kind: "err" });
          e.currentTarget.scrollIntoView?.({ block: "start" });
          return;
        }
        setMessage(null);
        save.mutate();
      }}
    >
      {override && (
        <p role="note" className="flex items-start gap-2 rounded-control border border-l-[3px] border-attention/40 bg-attention-soft px-3 py-2 text-sm text-attention">
          <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
          {t.overrideWarning}
        </p>
      )}
      <Notice message={message} onDismiss={() => setMessage(null)} dismissLabel={uk.common.close} />

      <section className="space-y-4" aria-label={t.sectionWhen}>
        <div className="space-y-1.5">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="text-sm font-medium text-text-main">{t.serviceDate}</span>
            {/* A new order is not "unclosed" yet: a past day reads as past. */}
            <OrderTiming serviceDate={draft.service_date} status={draft.service_date < today ? "done" : "submitted"} today={today} />
          </div>
          <div role="group" aria-label={t.quickDays} className="flex flex-wrap gap-2">
            {[0, 1, 2].map((n) => {
              const d = shiftDay(today, n);
              return (
                <Button key={n} type="button" size="sm" variant={draft.service_date === d ? "primary" : "outline"} aria-pressed={draft.service_date === d} onClick={() => set({ service_date: d })}>
                  {n === 0 ? t.dayTiming.today : n === 1 ? t.dayTiming.tomorrow : t.dayTiming.dayAfter}
                </Button>
              );
            })}
          </div>
          <DayPicker compact value={draft.service_date} onChange={(v) => set({ service_date: v })} labels={{ previous: t.previousDay, next: t.nextDay, day: t.serviceDate }} />
        </div>
        <Field id="order-deceased" label={t.deceasedLabel}>
          <Input id="order-deceased" value={draft.deceased} maxLength={200} onChange={(e) => set({ deceased: e.target.value })} />
        </Field>
      </section>

      <Section title={t.sectionCar}>
        <div className="space-y-2">
          <CarPicker id="order-car" label={t.carPickerLabel} cars={usableCars(draft.carId)} value={draft.carId} onChange={(carId) => set({ carId, legacyCar: "" })} required invalid={tried && draft.carId === null && !override} />
          {draft.carId === null && draft.legacyCar ? (
            <p className="text-sm text-attention">{t.carUnknown(draft.legacyCar)}</p>
          ) : (
            <p className="text-xs text-text-muted">{cars.length === 0 ? t.fleetEmptyForm : t.carNeededHint}</p>
          )}
          {draft.carId !== null && validDay && (
            <BusyHint busy={busyCar(draft.carId, mainCarBlocks)} own={mainCarBlocks} busyText={t.carBusyDay} freeText={t.carFreeDay} loading={schedule.isPending} unknown={scheduleUnknown} />
          )}
          {summary && <p className="figure text-sm font-medium text-text-main">{summary}</p>}
        </div>
      </Section>

      <Section title={t.sectionDelivery} aside={<Switch label={t.delivery} {...onOff} checked={draft.delivery.on} onChange={(on) => setDelivery({ on })} />}>
        {draft.delivery.on && (
          <div className="space-y-4">
            <Field id="delivery-time" label={t.deliveryTime}>
              <TimeField id="delivery-time" value={draft.delivery.time} onChange={(v) => setDelivery({ time: v })} />
            </Field>
            <Field id="delivery-departure" label={t.departure}>
              <Input id="delivery-departure" value={draft.delivery.departure} maxLength={300} onChange={(e) => setDelivery({ departure: e.target.value })} />
            </Field>
            <Field id="delivery-destination" label={t.destination}>
              <Input id="delivery-destination" value={draft.delivery.destination} maxLength={300} onChange={(e) => setDelivery({ destination: e.target.value })} />
            </Field>
            <StopsEditor idPrefix="delivery" label={t.stopsOptional} stops={draft.delivery.stops} onChange={(stops) => setDelivery({ stops })} />
          </div>
        )}
      </Section>

      <Section title={t.sectionRitual} aside={<Switch label={t.ritualSwitch} {...onOff} checked={draft.ritual.on} onChange={(on) => setRitual({ on })} />}>
        {draft.ritual.on ? (
          <div className="space-y-4">
            <div className="space-y-1.5">
              <Field id="ritual-place" label={t.ritualPlace}>
                <PlaceSelect
                  id="ritual-place"
                  places={places}
                  kinds={["mourning_house", "morgue"]}
                  value={draft.ritual.placeId}
                  includeInactive={override}
                  invalid={tried && draft.ritual.placeId === null}
                  placeholder={t.ritualPlacePick}
                  onChange={(p) =>
                    setDraft((d) => {
                      // A destination that is empty or still names the previous ritual place follows the ritual place;
                      // one typed by hand stays. The previous name comes from the list, so an edited order works too.
                      const prev = places.find((x) => x.id === d.ritual.placeId)?.name ?? "";
                      const dest = d.delivery.destination.trim();
                      const follows = !dest || (prev !== "" && sameText(dest, prev));
                      return {
                        ...d,
                        ritual: { ...d.ritual, placeId: p?.id ?? null },
                        delivery: follows ? { ...d.delivery, destination: p?.name ?? "" } : d.delivery,
                      };
                    })
                  }
                />
              </Field>
              {places.length === 0 && <p className="text-xs text-attention">{t.placesEmptyForm}</p>}
              {ritualPlace && validDay && (
                <BusyHint
                  busy={busyThatDay(schedule.data, `place:${ritualPlace.id}`, draft.service_date, order?.id, ritualSpan?.end)}
                  own={ritualSpan ? [ritualSpan] : []}
                  busyText={(spans) => t.placeBusyDay(ritualPlace.kind, spans)}
                  freeText={t.placeFreeDay(ritualPlace.kind)}
                  loading={schedule.isPending}
                  unknown={scheduleUnknown}
                />
              )}
            </div>
            <Field id="ritual-time" label={t.ritualTime}>
              <TimeField id="ritual-time" value={draft.ritual.time} aria-invalid={(tried && !isValidTime(draft.ritual.time)) || undefined} onChange={(v) => setRitual({ time: v })} />
            </Field>
            {ritualSpan && <p className="figure text-sm text-text-main">{ritualMinutes === 60 ? t.ritualLasts(clock(ritualSpan.end)) : t.ritualLastsMinutes(ritualMinutes, clock(ritualSpan.end))}</p>}
          </div>
        ) : (
          <p className="text-xs text-text-muted">{t.ritualHint}</p>
        )}
      </Section>

      <Section title={t.sectionCarriers} aside={<Switch label={t.carriers} {...onOff} checked={draft.carriers.on} onChange={(on) => setCarriers({ on })} />}>
        {draft.carriers.on && (
          <div className="space-y-4">
            {draft.delivery.on && (
              <div>
                <SwitchRow label={t.sameCar} checked={draft.sameCar} onChange={(sameCar) => set({ sameCar })} />
                {draft.sameCar && !draft.ritual.on && (
                  <p className="text-xs text-text-muted">
                    {t.sameCarHint}
                    {draft.delivery.destination.trim() && <> {t.carriersFromSame(draft.delivery.destination.trim())}.</>}
                  </p>
                )}
              </div>
            )}
            {carriersOwnCar && (
              <div className="space-y-2">
                <CarPicker
                  id="carriers-car"
                  label={t.carriersCar}
                  cars={usableCars(draft.carriersCarId)}
                  value={draft.carriersCarId}
                  onChange={(carriersCarId) => set({ carriersCarId, carriersLegacyCar: "" })}
                  required
                  invalid={tried && draft.carriersCarId === null && !override}
                />
                {draft.carriersCarId === null && draft.carriersLegacyCar && <p className="text-sm text-attention">{t.carUnknown(draft.carriersLegacyCar)}</p>}
                {draft.carriersCarId !== null && draft.carriersCarId !== draft.carId && validDay && (
                  <BusyHint busy={busyCar(draft.carriersCarId, ownCarBlocks)} own={ownCarBlocks} busyText={t.carBusyDay} freeText={t.carFreeDay} loading={schedule.isPending} unknown={scheduleUnknown} />
                )}
              </div>
            )}

            {draft.ritual.on && (
              <div className="space-y-1 border-l-2 border-primary/40 pl-3 text-sm">
                {!override &&
                  (carryLate ? (
                    <p className="font-medium text-attention">{t.carryPastMidnight}</p>
                  ) : (
                    <p className="figure font-medium text-text-main">{carry !== null ? t.carryAfterRitual(clock(carry)) : t.carryAfterRitualPending}</p>
                  ))}
                <p className="text-text-muted">{t.carriersFromRitual(ritualPlace?.name ?? "—")}</p>
              </div>
            )}

            <div className="grid gap-4 sm:grid-cols-2">
              {(!draft.ritual.on || override) && (
                <Field id="carriers-time" label={t.carriersTimeCar} hint={carriersTimeHint}>
                  <TimeField id="carriers-time" value={draft.carriers.time} aria-describedby={carriersTimeHint ? "carriers-time-hint" : undefined} onChange={(v) => setCarriers({ time: v })} />
                </Field>
              )}
              <Field id="carriers-count" label={t.crewLabel}>
                <Select id="carriers-count" value={draft.carriers.count} onChange={(e) => setCarriers({ count: e.target.value })} className="figure sm:w-40">
                  <option value="4">{t.crew(4)}</option>
                  <option value="6">{t.crew(6)}</option>
                </Select>
              </Field>
            </div>
            {!draft.ritual.on && !(draft.delivery.on && draft.sameCar) && (
              <Field id="carriers-departure" label={t.carriersFrom}>
                <Input id="carriers-departure" value={draft.carriers.departure} maxLength={300} onChange={(e) => setCarriers({ departure: e.target.value })} />
              </Field>
            )}
            <StopsEditor idPrefix="carriers" label={t.carriersStops} stops={draft.carriers.stops} onChange={(stops) => setCarriers({ stops })} />

            <fieldset className="space-y-2">
              <legend className="mb-1.5 text-sm font-medium text-text-main">{t.finalPoint}</legend>
              <div className="flex flex-wrap gap-x-5">
                {(["cemetery", "cremation"] as const).map((k) => (
                  <label key={k} className="inline-flex min-h-[44px] cursor-pointer items-center gap-2 text-sm text-text-main">
                    <input
                      type="radio"
                      name="final-kind"
                      value={k}
                      checked={draft.carriers.finalKind === k}
                      onChange={() => {
                        const current = places.find((p) => p.id === draft.carriers.finalPlaceId);
                        const fits = current && current.kind === (k === "cremation" ? "morgue" : "cemetery");
                        setCarriers({ finalKind: k, finalPlaceId: fits ? current.id : null });
                      }}
                      className="h-5 w-5 accent-[var(--primary)] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary focus-visible:ring-offset-2"
                    />
                    {t.finalKinds[k]}
                  </label>
                ))}
              </div>
              <Field id="carriers-final" label={draft.carriers.finalKind === "cremation" ? t.finalMorgueLabel : t.finalCemeteryLabel}>
                <PlaceSelect
                  id="carriers-final"
                  places={places}
                  kinds={[...finalKinds]}
                  value={draft.carriers.finalPlaceId}
                  includeInactive={override}
                  invalid={tried && draft.carriers.finalPlaceId === null}
                  placeholder={draft.carriers.finalKind === "cremation" ? t.finalMorguePick : t.finalCemeteryPick}
                  onChange={(p) => setCarriers({ finalPlaceId: p?.id ?? null })}
                />
              </Field>
              {draft.carriers.legacyCemetery && draft.carriers.finalPlaceId === null && <p className="text-xs text-attention">{t.finalLegacyHint(draft.carriers.legacyCemetery)}</p>}
            </fieldset>
          </div>
        )}
      </Section>

      <Section title={t.sectionMore}>
        <div>
          <SwitchRow label={t.militaryLabel} checked={draft.military} onChange={(military) => set({ military })} />
          <p className="text-xs text-text-muted">{t.militaryHint}</p>
        </div>
        <Field id="order-notes" label={t.notes}>
          <Input id="order-notes" value={draft.notes} maxLength={1000} onChange={(e) => set({ notes: e.target.value })} />
        </Field>
      </Section>

      {override && (
        <Section title={t.overrideTitle}>
          <Field id="override-status" label={t.overrideStatus}>
            <Select id="override-status" className="sm:w-60" value={extra.status} onChange={(e) => setExtra((x) => ({ ...x, status: e.target.value }))}>
              {Object.entries(t.statuses).map(([k, label]) => (
                <option key={k} value={k}>
                  {label}
                </option>
              ))}
            </Select>
          </Field>
          <div className="grid gap-4 sm:grid-cols-2">
            <Field id="override-ritual-minutes" label={t.overrideRitualMinutes} hint={t.overrideMinutesHint(15, 600)}>
              <Input id="override-ritual-minutes" className="figure" inputMode="numeric" value={extra.ritualMinutes} onChange={(e) => setExtra((x) => ({ ...x, ritualMinutes: e.target.value.replace(/\D/g, "").slice(0, 3) }))} />
            </Field>
            <Field id="override-trip-minutes" label={t.overrideTripMinutes} hint={t.overrideMinutesHint(15, 720)}>
              <Input id="override-trip-minutes" className="figure" inputMode="numeric" value={extra.tripMinutes} onChange={(e) => setExtra((x) => ({ ...x, tripMinutes: e.target.value.replace(/\D/g, "").slice(0, 3) }))} />
            </Field>
          </div>
          {draft.carriers.on && (
            <Field id="override-bearers" label={t.overrideBearers}>
              <textarea
                id="override-bearers"
                rows={3}
                value={extra.bearers}
                onChange={(e) => setExtra((x) => ({ ...x, bearers: e.target.value }))}
                className="w-full rounded-control border border-border bg-surface px-3 py-2 text-[0.9375rem] text-text-main focus-visible:border-primary focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-primary"
              />
            </Field>
          )}
          <Field id="override-reason" label={t.overrideReason}>
            <Input id="override-reason" value={extra.reason} maxLength={500} required aria-invalid={(tried && extra.reason.trim().length < 3) || undefined} onChange={(e) => setExtra((x) => ({ ...x, reason: e.target.value }))} />
          </Field>
        </Section>
      )}

      <div className={stickyActions}>
        <Button type="submit" className="min-h-[44px] w-full sm:w-auto" disabled={save.isPending}>
          {save.isPending ? t.saving : override ? t.overrideSave : order ? t.saveChanges : t.save}
        </Button>
      </div>
    </form>
  );
}
