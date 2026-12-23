/**
 * The order form's logic without its fields: the draft a person edits, its first problem, what is sent to the server
 * and what else holds a car or a place that day. The rules are described in components/OrderForm.tsx.
 */

import { uk, shiftDay } from "./i18n";
import { normalizePlate } from "./plate";
import { DAY, RITUAL_MINUTES, busySpans, carryStart, clock, daySegments, toMinutes, type BlockDraft, type Span } from "./timesheet";
import type { Car, OverrideInput, Place, Schedule } from "./types";
import type { TransportOrderDTO, TransportOrderInputDTO } from "@/platform/api/types";
import { isValidTime } from "@/ui/TimeField";

const t = uk.transport;

export type FinalKind = "cemetery" | "cremation";
export type FormMode = "desk" | "override";

export interface Draft {
  service_date: string;
  deceased: string;
  notes: string;
  military: boolean;
  /** The order's car (the delivery's, or the carriers' when there is no delivery). */
  carId: number | null;
  /** Old free-text car that is not in the fleet: kept as it was unless another car is chosen. */
  legacyCar: string;
  /** The carriers go in the same car (from the delivery's end point, or from the ritual place). */
  sameCar: boolean;
  carriersCarId: number | null;
  carriersLegacyCar: string;
  delivery: { on: boolean; departure: string; time: string; destination: string; stops: string[] };
  ritual: { on: boolean; placeId: number | null; time: string };
  carriers: {
    on: boolean;
    departure: string;
    count: string;
    /** Without a ritual: the carrying (car) time. With one it is computed (override: a typed time wins). */
    time: string;
    stops: string[];
    finalKind: FinalKind;
    finalPlaceId: number | null;
    /** Old rows: the free-text cemetery number, shown until a cemetery is chosen. */
    legacyCemetery: string;
  };
}

/** The override's own fields. */
export interface OverrideExtra {
  status: string;
  ritualMinutes: string;
  tripMinutes: string;
  bearers: string;
  reason: string;
}

const same = (a: string, b: string) => normalizePlate(a) === normalizePlate(b) && a.trim() !== "";
export const sameText = (a: string, b: string) => a.trim().toLowerCase() === b.trim().toLowerCase();

export function carIdOf(car: { car_id?: number | null; car_number: string } | null | undefined, cars: Car[]): number | null {
  if (!car) return null;
  if (car.car_id) return car.car_id;
  return cars.find((c) => same(c.plate, car.car_number))?.id ?? null;
}

export function draftFrom(day: string, order?: TransportOrderDTO, cars: Car[] = []): Draft {
  const d = order?.delivery ?? null;
  const c = order?.carriers ?? null;
  const r = order?.ritual ?? null;
  const dId = carIdOf(d, cars);
  const cId = carIdOf(c, cars);
  const carId = d ? dId : cId;
  const legacyCar = (d ? d.car_number : c?.car_number) ?? "";
  // Same car: both parts have the car and the carrying departs from the delivery's end (or from the ritual place).
  const carsMatch = !!d && !!c && (dId !== null ? dId === cId : same(d.car_number, c.car_number) || (!d.car_number && !c.car_number));
  const sameCar = order ? carsMatch && (r !== null || sameText(c!.departure, d!.destination)) : true;
  return {
    service_date: order?.service_date ?? day,
    deceased: order?.deceased ?? "",
    notes: order?.notes ?? "",
    military: order?.military ?? false,
    carId,
    legacyCar: carId === null ? legacyCar : "",
    sameCar,
    carriersCarId: d && c ? cId : null,
    carriersLegacyCar: d && c && cId === null ? c.car_number : "",
    delivery: {
      on: order ? d !== null : true,
      departure: d?.departure ?? "",
      time: d?.time ?? "",
      destination: d?.destination ?? "",
      stops: d?.stops ?? [],
    },
    ritual: { on: r !== null, placeId: r?.place_id ?? null, time: r?.time ?? "" },
    carriers: {
      on: order ? c !== null : false,
      departure: c?.departure ?? "",
      count: String(c?.count ?? 6),
      time: c?.time ?? "",
      stops: c?.stops ?? [],
      finalKind: c?.final?.kind ?? "cemetery",
      finalPlaceId: c?.final?.place_id ?? null,
      legacyCemetery: c && !c.final ? c.cemetery_number : "",
    },
  };
}

/** The carriers ride in the delivery's car: the switch, or the same fleet car picked for both. */
export function oneCar(d: Draft): boolean {
  if (!d.delivery.on || !d.carriers.on) return false;
  return d.sameCar || (d.carriersCarId !== null && d.carriersCarId === d.carId);
}

/** The draft in the shape of the booking helpers. */
export function blockDraft(d: Draft, extra?: { ritualMinutes?: number; tripMinutes?: number; explicitCarry?: boolean }): BlockDraft {
  return {
    delivery: { on: d.delivery.on, time: d.delivery.time },
    ritual: { on: d.ritual.on, time: d.ritual.time },
    carriers: { on: d.carriers.on, time: d.carriers.time },
    oneCar: oneCar(d),
    ...extra,
  };
}

/**
 * Every problem a person can fix, in the form's order. The server checks everything again.
 * Desk: the rules of the normal path (car from the fleet, ritual place and time, order of times, final point).
 * Override: shape only (times, crew, at least one part, the places chosen).
 */
export function draftProblems(d: Draft, mode: FormMode = "desk"): string[] {
  const out: string[] = [];
  const desk = mode === "desk";
  /** «Доставка. Заповніть: Звідки, Час. Вкажіть час у форматі ГГ:ХХ.», naming only what is empty or wrong. */
  const part = (title: string, wrong: [string, boolean][], time: boolean) => {
    const what = wrong.filter(([, bad]) => bad).map(([label]) => label);
    if (what.length > 0) out.push([`${title}.`, t.fieldsMissing(what.join(", ")), ...(time ? [t.timeInvalid] : [])].join(" "));
  };
  if (!d.deceased.trim()) out.push(t.fieldsMissing(t.deceasedLabel));
  if (!d.delivery.on && !d.carriers.on) out.push(t.atLeastOne);
  else {
    if (d.carId === null && (desk || !d.legacyCar.trim())) out.push(t.carNeeded);
    if (d.delivery.on && d.carriers.on && !d.sameCar && d.carriersCarId === null && (desk || !d.carriersLegacyCar.trim())) out.push(`${t.carriersCar}: ${t.carNeeded}`);
  }
  const ritualOn = d.ritual.on;
  const deliveryTime = isValidTime(d.delivery.time);
  if (d.delivery.on) {
    part(t.delivery, [[t.departure, !d.delivery.departure.trim()], [t.deliveryTime, !deliveryTime], [t.destination, !ritualOn && !d.delivery.destination.trim()]], !deliveryTime);
  }
  if (ritualOn) {
    if (d.ritual.placeId === null) out.push(t.ritualNeedPlace);
    if (!isValidTime(d.ritual.time)) out.push(t.ritualNeedTime);
    else if (desk) {
      const r = toMinutes(d.ritual.time)!;
      if (r + RITUAL_MINUTES > DAY) out.push(t.ritualPastMidnight);
      // The carriers start when the ritual ends, and that must be before midnight (a ritual alone may end at 24:00).
      else if (d.carriers.on && r + RITUAL_MINUTES >= DAY) out.push(t.carryPastMidnight);
      if (d.delivery.on && deliveryTime && r < toMinutes(d.delivery.time)!) out.push(t.ritualBeforeDelivery(d.delivery.time));
    }
  }
  if (d.carriers.on) {
    const n = Number(d.carriers.count);
    const ownFrom = !ritualOn && !(d.delivery.on && d.sameCar);
    const needTime = desk ? !ritualOn : !ritualOn || d.carriers.time !== "";
    const badTime = needTime && !isValidTime(d.carriers.time);
    part(t.carriers, [[t.carriersFrom, ownFrom && !d.carriers.departure.trim()], [t.crewLabel, n !== 4 && n !== 6], [t.carriersTime, badTime]], badTime);
    if (desk && !ritualOn && !badTime && deliveryTime && oneCar(d) && toMinutes(d.carriers.time)! < toMinutes(d.delivery.time)!) out.push(t.carryBeforeDelivery(d.delivery.time));
    if (d.carriers.finalPlaceId === null) out.push(t.finalNeed);
  }
  return out;
}

export function toInput(d: Draft, cars: Car[] = [], places: Place[] = [], mode: FormMode = "desk"): TransportOrderInputDTO {
  const clean = (stops: string[]) => stops.map((s) => s.trim()).filter(Boolean);
  const car = (id: number | null, legacy: string) => {
    const found = id === null ? undefined : cars.find((c) => c.id === id);
    return { car_id: id, car_number: found ? found.display : legacy.trim() };
  };
  const ritualPlace = d.ritual.on ? (places.find((p) => p.id === d.ritual.placeId)?.name ?? "") : "";
  const main = car(d.carId, d.legacyCar);
  const carriersCar = d.delivery.on && !d.sameCar ? car(d.carriersCarId, d.carriersLegacyCar) : main;
  const carriersFrom = d.ritual.on ? ritualPlace : d.delivery.on && d.sameCar ? d.delivery.destination.trim() : d.carriers.departure.trim();
  // With a ritual the carrying time is the ritual's end (the server computes it again). The override sends what was
  // typed, or nothing so that the server computes it with the override's ritual length.
  const carry = d.ritual.on && mode === "desk" ? carryStart(blockDraft(d)) : null;
  // A carry at 24:00 or later is never sent as a time: the server refuses it with its own message.
  const carryTime = carry !== null && carry < DAY ? clock(carry) : null;
  return {
    service_date: d.service_date,
    deceased: d.deceased.trim(),
    notes: d.notes.trim(),
    military: d.military,
    delivery: d.delivery.on
      ? { ...main, departure: d.delivery.departure.trim(), time: d.delivery.time, destination: d.delivery.destination.trim() || ritualPlace, stops: clean(d.delivery.stops) }
      : null,
    ritual: d.ritual.on && d.ritual.placeId !== null ? { place_id: d.ritual.placeId, time: d.ritual.time } : null,
    carriers: d.carriers.on
      ? {
          ...carriersCar,
          departure: carriersFrom,
          count: Number(d.carriers.count) as 4 | 6,
          time: carryTime !== null ? carryTime : d.ritual.on && mode === "desk" ? "" : d.carriers.time,
          stops: clean(d.carriers.stops),
          final: { kind: d.carriers.finalKind, place_id: d.carriers.finalPlaceId as number },
        }
      : null,
  };
}

/** Bearers typed «через кому або з нового рядка». */
export function parseBearers(text: string): string[] {
  return text
    .split(/[\n,;]/)
    .map((s) => s.trim())
    .filter(Boolean);
}

/** The override's own fields; the problem with them, or null. */
export function overrideProblem(d: Draft, x: OverrideExtra): string | null {
  const r = Number(x.ritualMinutes);
  const tr = Number(x.tripMinutes);
  if (!Number.isInteger(r) || r < 15 || r > 600 || !Number.isInteger(tr) || tr < 15 || tr > 720) return t.overrideMinutesBad;
  if (d.carriers.on && parseBearers(x.bearers).length > Number(d.carriers.count)) return t.overrideBearersTooMany(Number(d.carriers.count));
  const reason = x.reason.trim();
  if (reason.length < 3 || reason.length > 500) return t.overrideReasonNeed;
  return null;
}

export function toOverrideInput(d: Draft, x: OverrideExtra, initialBearers: string[], cars: Car[], places: Place[]): OverrideInput {
  const bearers = parseBearers(x.bearers);
  const changed = bearers.length !== initialBearers.length || bearers.some((b, i) => b !== initialBearers[i]);
  return {
    ...toInput(d, cars, places, "override"),
    status: x.status as OverrideInput["status"],
    ritual_minutes: Number(x.ritualMinutes),
    trip_minutes: Number(x.tripMinutes),
    ...(changed ? { bearers } : {}),
    reason: x.reason.trim(),
  };
}

/**
 * What else holds a car or a place that day (the order being edited left out), merged. `nextUntil`: the draft's own
 * time runs past midnight up to this minute (counted from the day's midnight, so > 1440), and the next day's bookings
 * that start before it are added, shifted by a day (the server checks the neighbouring days too).
 */
export function busyThatDay(schedule: Schedule | undefined, resource: string, day: string, excludeOrder?: number, nextUntil?: number): Span[] {
  const bookings = (schedule?.bookings ?? []).filter((b) => !(b.source === "order" && b.id === excludeOrder));
  const today = daySegments(bookings, resource, day);
  if (nextUntil === undefined || nextUntil <= DAY) return busySpans(today);
  const next = daySegments(bookings, resource, shiftDay(day, 1))
    .filter((s) => s.start + DAY < nextUntil)
    .map((s) => ({ ...s, start: s.start + DAY, end: s.end + DAY }));
  return busySpans([...today, ...next]);
}

/** The latest end of the draft's own spans, or undefined when there are none. */
export function lastEnd(spans: Span[]): number | undefined {
  return spans.length > 0 ? Math.max(...spans.map((s) => s.end)) : undefined;
}
