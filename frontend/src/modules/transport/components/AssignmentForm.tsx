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
import { Switch } from "@/ui/Switch";
import { TimeField, isValidTime } from "@/ui/TimeField";
import { CarPicker } from "./CarPicker";
import { carIdOf } from "./OrderForm";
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
          <div>
            <label htmlFor="assign-delivery-time" className="mb-1.5 block text-sm font-medium text-text-main">
              {t.deliveryTime}
            </label>
            <TimeField id="assign-delivery-time" value={dTime} onChange={setDTime} />
          </div>
          <StopsEditor idPrefix="assign-delivery" label={t.stopsOptional} stops={dStops} onChange={setDStops} />
        </fieldset>
      )}
      {r && (
        <fieldset className="space-y-4 border-t border-border pt-5">
          <legend className="mb-2 text-base font-semibold text-text-main">{t.sectionRitual}</legend>
          <div>
            <label htmlFor="assign-ritual-place" className="mb-1.5 block text-sm font-medium text-text-main">
              {t.ritualPlace}
            </label>
            <PlaceSelect
              id="assign-ritual-place"
              places={places.data?.items ?? (r.place_id !== null ? [{ id: r.place_id, kind: r.place_kind || "mourning_house", name: r.place, address: "", note: "", active: true }] : [])}
              kinds={["mourning_house", "morgue"]}
              value={rPlace}
              placeholder={t.ritualPlacePick}
              onChange={(p) => setRPlace(p?.id ?? null)}
            />
          </div>
          <div>
            <label htmlFor="assign-ritual-time" className="mb-1.5 block text-sm font-medium text-text-main">
              {t.ritualTime}
            </label>
            <TimeField id="assign-ritual-time" value={rTime} onChange={setRTime} />
          </div>
        </fieldset>
      )}
      {c && (
        <fieldset className="space-y-4 border-t border-border pt-5">
          <legend className="mb-2 text-base font-semibold text-text-main">{t.assignCarriers}</legend>
          {d && (
            <div className="flex min-h-[44px] items-center justify-between gap-3">
              <span className="text-sm font-medium text-text-main">{t.sameCar}</span>
              <Switch label={t.sameCar} onText={uk.system.on} offText={uk.system.off} checked={sameCar} onChange={setSameCar} />
            </div>
          )}
          {!(d && sameCar) && <CarPicker id="assign-carriers-car" label={t.carriersCar} cars={usable(cCar)} value={cCar} onChange={setCCar} />}
          {r ? (
            <p className="figure border-l-2 border-primary/40 pl-3 text-sm font-medium text-text-main">{carryPastMidnight ? t.carryPastMidnight : carryAt ? t.carryAfterRitual(carryAt) : t.carryAfterRitualPending}</p>
          ) : (
            <div>
              <label htmlFor="assign-carriers-time" className="mb-1.5 block text-sm font-medium text-text-main">
                {t.carriersTimeCar}
              </label>
              <TimeField id="assign-carriers-time" value={cTime} onChange={setCTime} />
            </div>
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
