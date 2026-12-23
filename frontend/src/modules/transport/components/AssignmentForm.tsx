/**
 * The dispatcher's change of car, time and stops of an open order (the desk's text is not touched).
 * With a ritual its place and time can move too, and the carrying time follows the ritual (no field of its own).
 */

import { useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { transportApi } from "@/modules/transport/api";
import { transportError } from "@/modules/transport/errors";
import { uk } from "@/modules/transport/i18n";
import type { Car } from "@/modules/transport/types";
import type { TransportOrderDTO } from "@/platform/api/types";
import { Button } from "@/ui/Button";
import { Notice, type NoticeMessage } from "@/ui/Notice";
import { TimeField, isValidTime } from "@/ui/TimeField";
import { CarPicker } from "./CarPicker";
import { Field, SwitchRow } from "./Field";
import { carIdOf } from "@/modules/transport/orderDraft";
import { PlaceSelect } from "./PlaceSelect";
import { StopsEditor } from "./StopsEditor";
import { DAY, RITUAL_MINUTES, clock, toMinutes } from "@/modules/transport/timesheet";

const t = uk.transport;

export function AssignmentForm({ order, cars, onDone }: { order: TransportOrderDTO; cars: Car[]; onDone: (saved: TransportOrderDTO) => void }) {
  const d = order.delivery;
  const c = order.carriers;
  const dCar0 = carIdOf(d, cars);
  const cCar0 = carIdOf(c, cars);
  const [dCar, setDCar] = useState<number | null>(dCar0);
  const [dTime, setDTime] = useState(d?.time ?? "");
  const [dStops, setDStops] = useState(d?.stops ?? []);
  const [sameCar, setSameCar] = useState(!!d && !!c && order.same_car);
  const [cCar, setCCar] = useState<number | null>(cCar0);
  const [cTime, setCTime] = useState(c?.time ?? "");
  const [cStops, setCStops] = useState(c?.stops ?? []);
  const r = order.ritual;
  const [rPlace, setRPlace] = useState<number | null>(r?.place_id ?? null);
  const [rTime, setRTime] = useState(r?.time ?? "");
  const places = useQuery({ queryKey: ["transport", "places"], queryFn: () => transportApi.places(), enabled: !!r, staleTime: 60_000 });
  const ritualStart = toMinutes(rTime);
  const ritualEnd = r && ritualStart !== null ? ritualStart + (r.minutes || RITUAL_MINUTES) : null;
  // The carriers start when the ritual ends, which must be before midnight (the server refuses 24:00 and later).
  const carryPastMidnight = !!c && ritualEnd !== null && ritualEnd >= DAY;
  const carryAt = ritualEnd !== null && !carryPastMidnight ? clock(ritualEnd) : "";
  const [message, setMessage] = useState<NoticeMessage | null>(null);
  const usable = (current: number | null) => cars.filter((x) => x.active || x.id === current);

  const save = useMutation({
    mutationFn: () => {
      const clean = (s: string[]) => s.map((x) => x.trim()).filter(Boolean);
      const carrierCar = d && sameCar ? dCar : cCar;
      return transportApi.assign(order.id, {
        ...(d ? { delivery: { car_id: dCar as number, time: dTime, stops: clean(dStops) } } : {}),
        // With a ritual the carrying time follows it: sending one is refused.
        ...(c ? { carriers: { car_id: carrierCar as number, ...(r ? {} : { time: cTime }), stops: clean(cStops), same_car: !!d && sameCar } } : {}),
        ...(r ? { ritual: { ...(rPlace !== null ? { place_id: rPlace } : {}), time: rTime } } : {}),
      });
    },
    onSuccess: onDone,
    onError: (err: Error) => setMessage({ text: transportError(err), kind: "err" }),
  });

  return (
    <form
      className="space-y-5"
      noValidate
      onSubmit={(e) => {
        e.preventDefault();
        if ((d && dCar === null) || (c && !(d && sameCar) && cCar === null) || (c && !d && cCar === null)) return setMessage({ text: t.assignNeedCar, kind: "err" });
        if ((d && !isValidTime(dTime)) || (c && !r && !isValidTime(cTime))) return setMessage({ text: t.timeInvalid, kind: "err" });
        if (r && rPlace === null) return setMessage({ text: t.ritualNeedPlace, kind: "err" });
        if (r && !isValidTime(rTime)) return setMessage({ text: t.ritualNeedTime, kind: "err" });
        if (carryPastMidnight) return setMessage({ text: t.carryPastMidnight, kind: "err" });
        setMessage(null);
        save.mutate();
      }}
    >
      <p className="text-sm text-text-muted">
        {order.organisation.name} · {order.deceased}
      </p>
      <Notice message={message} onDismiss={() => setMessage(null)} dismissLabel={uk.common.close} />
      {d && (
        <fieldset className="space-y-4">
          <legend className="mb-2 text-base font-semibold text-text-main">{t.assignDelivery}</legend>
          <CarPicker id="assign-delivery-car" label={t.carPickerLabel} cars={usable(dCar)} value={dCar} onChange={setDCar} />
          <Field id="assign-delivery-time" label={t.deliveryTime}>
            <TimeField id="assign-delivery-time" value={dTime} onChange={setDTime} />
          </Field>
          <StopsEditor idPrefix="assign-delivery" label={t.stopsOptional} stops={dStops} onChange={setDStops} />
        </fieldset>
      )}
      {r && (
        <fieldset className="space-y-4 border-t border-border pt-5">
          <legend className="mb-2 text-base font-semibold text-text-main">{t.sectionRitual}</legend>
          <Field id="assign-ritual-place" label={t.ritualPlace}>
            <PlaceSelect
              id="assign-ritual-place"
              places={places.data?.items ?? (r.place_id !== null ? [{ id: r.place_id, kind: r.place_kind || "mourning_house", name: r.place, address: "", note: "", active: true }] : [])}
              kinds={["mourning_house", "morgue"]}
              value={rPlace}
              placeholder={t.ritualPlacePick}
              onChange={(p) => setRPlace(p?.id ?? null)}
            />
          </Field>
          <Field id="assign-ritual-time" label={t.ritualTime}>
            <TimeField id="assign-ritual-time" value={rTime} onChange={setRTime} />
          </Field>
        </fieldset>
      )}
      {c && (
        <fieldset className="space-y-4 border-t border-border pt-5">
          <legend className="mb-2 text-base font-semibold text-text-main">{t.assignCarriers}</legend>
          {d && (
            <SwitchRow label={t.sameCar} checked={sameCar} onChange={setSameCar} />
          )}
          {!(d && sameCar) && <CarPicker id="assign-carriers-car" label={t.carriersCar} cars={usable(cCar)} value={cCar} onChange={setCCar} />}
          {r ? (
            <p className="figure border-l-2 border-primary/40 pl-3 text-sm font-medium text-text-main">{carryPastMidnight ? t.carryPastMidnight : carryAt ? t.carryAfterRitual(carryAt) : t.carryAfterRitualPending}</p>
          ) : (
            <Field id="assign-carriers-time" label={t.carriersTimeCar}>
              <TimeField id="assign-carriers-time" value={cTime} onChange={setCTime} />
            </Field>
          )}
          <StopsEditor idPrefix="assign-carriers" label={t.carriersStops} stops={cStops} onChange={setCStops} />
        </fieldset>
      )}
      <Button type="submit" className="min-h-[44px] w-full sm:w-auto" disabled={save.isPending}>
        {save.isPending ? t.saving : uk.common.save}
      </Button>
    </form>
  );
}
