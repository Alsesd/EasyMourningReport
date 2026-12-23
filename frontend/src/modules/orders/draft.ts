/**
 * The order form's state and the pure rules around it: what is sent on autosave, how lines get their server ids
 * back while the desk keeps typing, which booking parts are chosen, and the times the pickers compare.
 */

import { recentSigners } from "./signers";
import type { Booking, Details, Order, OrderInput, PlaceSlots, ProductKind, TripPick } from "./types";

/** A line as the form holds it; `key` is stable across saves (new lines have id 0 until the server answers). */
export interface FormLine {
  key: string;
  id: number;
  kind: ProductKind;
  product_id: number;
  name: string;
  unit_price_cents: number;
  quantity: number;
  ready_by: string;
  refresh_price: boolean;
  catalog_price_cents: number | null;
  /** The desk types the price (a product without a fixed one, «Доплата»). */
  free_price: boolean;
  prepared_at: number;
}

export interface OrderForm {
  service_date: string;
  deceased: string;
  notes: string;
  military: boolean;
  booking: Booking;
  details: Details;
  lines: FormLine[];
}

let seq = 0;
export const newKey = () => `n${++seq}`;

export function emptyBooking(): Booking {
  return { ritual: null, delivery: null, carriers: null, same_car: false };
}

export function emptyTrip(patch: Partial<TripPick> = {}): TripPick {
  return {
    place_id: 0,
    departure: "",
    destination: "",
    final_kind: "",
    time: "",
    car_id: 0,
    count: 0,
    ...patch,
  };
}

export function emptyDetails(): Details {
  return {
    contract_no: "",
    provider_id: 0,
    provider: "",
    contact: "",
    contact_reserve: "",
    address: "",
    death_cause: "",
    certificate_issuer: "",
    customer: "",
    certificate: "",
    cemetery_id: 0,
    cemetery: "",
    cemetery_address: "",
    street: "",
    row: "",
    sector: "",
    plot: "",
    burial_time: "",
    grave_size: "",
    burial_kind: "",
    goods_address: "",
    goods_time: "",
    body_address: "",
    body_time: "",
    service_address: "",
    service_time: "",
    marker: "",
    ribbons: [],
    other: "",
    payment: "",
    receipt_no: "",
    receipt_date: "",
    signer: "",
  };
}

/** A new form; the signer is whoever signed last on this device. */
export function emptyForm(date: string): OrderForm {
  return {
    service_date: date,
    deceased: "",
    notes: "",
    military: false,
    booking: emptyBooking(),
    details: { ...emptyDetails(), signer: recentSigners()[0] ?? "" },
    lines: [],
  };
}

export function formFromOrder(o: Order): OrderForm {
  return {
    service_date: o.service_date,
    deceased: o.deceased,
    notes: o.notes,
    military: o.military,
    booking: {
      ritual: o.booking.ritual ? { ...o.booking.ritual } : null,
      delivery: o.booking.delivery ? { ...o.booking.delivery } : null,
      carriers: o.booking.carriers ? { ...o.booking.carriers } : null,
      same_car: o.booking.same_car,
    },
    details: {
      ...emptyDetails(),
      ...o.details,
      ribbons: [...(o.details?.ribbons ?? [])],
    },
    lines: o.items.map((it) => ({
      key: `i${it.id}`,
      id: it.id,
      kind: it.kind,
      product_id: it.product_id,
      name: it.name,
      unit_price_cents: it.unit_price_cents,
      quantity: it.quantity,
      ready_by: it.ready_by,
      refresh_price: false,
      catalog_price_cents: it.catalog_price_cents,
      free_price: Boolean(it.free_price),
      prepared_at: it.prepared_at,
    })),
  };
}

export function toInput(f: OrderForm, revision?: number): OrderInput {
  return {
    revision,
    service_date: f.service_date,
    deceased: f.deceased,
    notes: f.notes,
    military: f.military,
    booking: f.booking,
    details: f.details,
    items: f.lines.map((l) => ({
      id: l.id,
      product_id: l.product_id,
      quantity: l.quantity,
      ready_by: l.ready_by,
      ...(l.refresh_price ? { refresh_price: true } : {}),
      ...(l.free_price ? { unit_price_cents: l.unit_price_cents } : {}),
    })),
  };
}

/**
 * After a save: lines sent without an id get the id the server gave them (the server keeps the sent order), and the
 * snapshot fields (name, price) follow the server. Lines added or removed since the send are kept as the desk left them.
 */
export function mergeSaved(current: OrderForm, sentKeys: string[], saved: Order): OrderForm {
  const byKey = new Map<string, Order["items"][number]>();
  sentKeys.forEach((k, i) => {
    if (saved.items[i]) byKey.set(k, saved.items[i]);
  });
  return {
    ...current,
    lines: current.lines.map((l) => {
      const s = byKey.get(l.key);
      if (!s || s.product_id !== l.product_id) return l;
      return {
        ...l,
        id: s.id,
        name: s.name,
        kind: s.kind,
        // A typed price is the desk's: more may have been typed while the save was on its way.
        unit_price_cents: s.free_price ? l.unit_price_cents : s.unit_price_cents,
        free_price: Boolean(s.free_price),
        catalog_price_cents: s.catalog_price_cents,
        prepared_at: s.prepared_at,
        refresh_price: l.refresh_price && s.unit_price_cents !== s.catalog_price_cents,
      };
    }),
  };
}

/** Adds a catalogue product as a line, or one more of it when it is already there. */
export function addProduct(f: OrderForm, p: { id: number; name: string; price_cents: number | null; free_price?: boolean }, kind: ProductKind): OrderForm {
  const at = f.lines.findIndex((l) => l.product_id === p.id);
  if (at >= 0 && p.free_price) return f; // its line is there: the amount changes, not the count
  if (at >= 0) {
    return {
      ...f,
      lines: f.lines.map((l, i) => (i === at ? { ...l, quantity: l.quantity + 1 } : l)),
    };
  }
  const line: FormLine = {
    key: newKey(),
    id: 0,
    kind,
    product_id: p.id,
    name: p.name,
    unit_price_cents: p.price_cents ?? 0,
    quantity: 1,
    ready_by: "",
    refresh_price: false,
    catalog_price_cents: p.price_cents,
    free_price: Boolean(p.free_price),
    prepared_at: 0,
  };
  return { ...f, lines: [...f.lines, line] };
}

export function sums(lines: FormLine[]) {
  let goods = 0;
  let services = 0;
  for (const l of lines) {
    const s = l.unit_price_cents * l.quantity;
    if (l.kind === "service") services += s;
    else goods += s;
  }
  return { goods, services, total: goods + services };
}

/**
 * The grave's cemetery and the carrying-out's destination are one place: choosing it fills the carrying-out too while
 * that one is empty or was the same.
 */
export function withCemetery(f: OrderForm, id: number, places: PlaceSlots[]): OrderForm {
  const c = f.booking.carriers;
  const follow = c && c.final_kind === "cemetery" && (!c.place_id || c.place_id === f.details.cemetery_id);
  const place = places.find((p) => p.id === id);
  return {
    ...f,
    details: { ...f.details, cemetery_id: id, cemetery: place?.name ?? "", cemetery_address: place?.address ?? "" },
    booking: follow ? { ...f.booking, carriers: { ...c, place_id: id } } : f.booking,
  };
}

/** Whose order it is while the deceased's name may not be known yet; "" when nobody is named. */
export function whoOf(o: { deceased: string; details: Pick<Details, "customer" | "contact"> }): string {
  return o.deceased || o.details.customer || o.details.contact;
}

/** True when the desk has chosen something to hold (a hall with a time, or a car). */
export function holdable(b: Booking): boolean {
  return Boolean((b.ritual && b.ritual.place_id && b.ritual.start) || b.delivery?.car_id || b.carriers?.car_id);
}

/** The part of the booking a hold depends on; when it changes, the server drops the hold. */
export function bookingKey(f: OrderForm): string {
  return JSON.stringify([f.service_date, f.booking]);
}

export function toMinutes(t: string): number {
  const m = /^(\d{2}):(\d{2})$/.exec(t);
  return m ? Number(m[1]) * 60 + Number(m[2]) : NaN;
}

export function fromMinutes(n: number): string {
  const h = Math.floor(n / 60);
  return `${String(h).padStart(2, "0")}:${String(n % 60).padStart(2, "0")}`;
}

export function overlaps(aStart: number, aEnd: number, bStart: number, bEnd: number): boolean {
  return aStart < bEnd && bStart < aEnd;
}

/**
 * The stretch of the day a car part would take, as the busy check sees it (approximately: the dispatcher's rules
 * are on the server, which has the final word): the delivery from its time for one trip; the carriers from the
 * ritual's end, or their own time without a ritual. One car for both parts is taken as one block, from the first
 * start to the last end (orderBookings in internal/transport/booking.go).
 */
export function tripWindow(b: Booking, part: "delivery" | "carriers", ritualMinutes: number, tripMinutes: number): [number, number] | null {
  const delivery = toMinutes(b.delivery?.time ?? "");
  const carriers = b.ritual?.start ? toMinutes(b.ritual.start) + ritualMinutes : toMinutes(b.carriers?.time ?? "");
  const oneCar = b.delivery && b.carriers && (b.same_car || (b.delivery.car_id !== 0 && b.delivery.car_id === b.carriers.car_id));
  if (oneCar && !Number.isNaN(delivery) && !Number.isNaN(carriers)) {
    return [Math.min(delivery, carriers), Math.max(delivery, carriers) + tripMinutes];
  }
  const start = part === "delivery" ? delivery : carriers;
  return Number.isNaN(start) ? null : [start, start + tripMinutes];
}

/** The up to three free starts closest to a taken one, in the order of the day. */
export function nearest(starts: string[], taken: string): string[] {
  const away = (s: string) => Math.abs(toMinutes(s) - toMinutes(taken));
  return [...starts].sort((a, b) => away(a) - away(b)).slice(0, 3).sort();
}

/** The server's problem for a form field ("booking.ritual.start", "items.2"), if any. */
export function problemFor(problems: { field: string; message: string }[], field: string): string | undefined {
  return problems.find((p) => p.field === field || p.field.startsWith(`${field}.`))?.message;
}
