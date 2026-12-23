/** Order-desk API shapes (internal/orders/http.go), owned by this module. */

export type OrderStatus = "draft" | "placed" | "cancelled";
export type ProductKind = "goods" | "service";

export interface RitualPick {
  place_id: number;
  start: string;
}

export interface TripPick {
  place_id: number;
  departure: string;
  destination: string;
  final_kind: "" | "cemetery" | "cremation";
  time: string;
  car_id: number;
  count: number;
}

export interface Booking {
  ritual: RitualPick | null;
  delivery: TripPick | null;
  carriers: TripPick | null;
  same_car: boolean;
}

/** The general fields of the contract form («Договір-замовлення»); empty times are taken from the booking on print. */
export interface Details {
  /** The number written on the paper contract («ДОГОВІР-ЗАМОВЛЕННЯ № …»). */
  contract_no: string;
  /** The private ritual provider the order comes from (0: the division's own); the server keeps its name with the order. */
  provider_id: number;
  provider: string;
  /** Whom to ask about the order (a phone number, a name). */
  contact: string;
  contact_reserve: string;
  address: string;
  death_cause: string;
  certificate_issuer: string;
  customer: string;
  certificate: string;
  /** A registered cemetery (transport places); name and address as they were when chosen (set by the server). */
  cemetery_id: number;
  cemetery: string;
  cemetery_address: string;
  street: string;
  row: string;
  sector: string;
  plot: string;
  burial_time: string;
  /** «Розмір могили» and «Вид поховання»; empty prints the form's own wording («стандартний», «закопування …»). */
  grave_size: string;
  burial_kind: string;
  goods_address: string;
  goods_time: string;
  body_address: string;
  body_time: string;
  service_address: string;
  service_time: string;
  marker: string;
  ribbons: string[];
  other: string;
  payment: "" | "cash" | "cashless";
  receipt_no: string;
  receipt_date: string;
  /** Who signs for the executor (e.g. «Т.П.Люлько»). */
  signer: string;
}

export interface OrderItem {
  id: number;
  kind: ProductKind;
  product_id: number;
  name: string;
  unit_price_cents: number;
  quantity: number;
  ready_by: string;
  prepared_at: number;
  prepared_by: string;
  sum_cents: number;
  /** The catalogue's price now; null when the product left the catalogue. */
  catalog_price_cents: number | null;
  /** A product without a fixed price: the desk types this line's. */
  free_price?: boolean;
  /** The effective ready-by time (its own, else the order's first booked time); "" for services. */
  due: string;
  overdue: boolean;
}

export interface Problem {
  field: string;
  message: string;
  /** The order can be placed without it: the desk is reminded. */
  later?: boolean;
}

export interface OrderEvent {
  at: number;
  user_name: string;
  kind: string;
  note: string;
  lines: string[] | null;
}

export interface TransportPlace {
  place_id: number;
  name: string;
  start: string;
  end: string;
}

export interface TransportTrip {
  from: string;
  to: string;
  start: string;
  end: string;
  car_id: number;
  plate: string;
  car_label: string;
}

export interface TransportState {
  status: string;
  status_label: string;
  ritual: TransportPlace | null;
  delivery: TransportTrip | null;
  carriers: TransportTrip | null;
  changes: string[];
  /** The dispatcher refused it or a military order took its car: the desk must book again (`note` says why). */
  needs_action: boolean;
  note: string;
}

export interface Order {
  id: number;
  status: OrderStatus;
  organisation_id: number;
  organisation_name: string;
  service_date: string;
  deceased: string;
  notes: string;
  military: boolean;
  booking: Booking;
  details: Details;
  items: OrderItem[];
  goods_sum_cents: number;
  services_sum_cents: number;
  sum_cents: number;
  goods_count: number;
  prepared_count: number;
  first_time: string;
  revision: number;
  created_by: string;
  updated_by: string;
  updated_at: number;
  placed_at: number;
  /** Unix seconds while a hold is live. */
  hold_until: number | null;
  /** Booked ahead: the slot is kept to the end of the service date; `reservation` is its hall (null: no hall chosen). */
  reserved: boolean;
  reservation: TransportPlace | null;
  /** Why a changed choice did not move the reservation. */
  reserve_note?: string;
  /** Placed without its hall or cars: `problems` is what is still to choose. */
  short: boolean;
  stale: boolean;
  problems: Problem[];
  transport: TransportState | null;
  history?: OrderEvent[];
  hold_dropped?: boolean;
  mine: boolean;
}

export interface ItemInput {
  id: number;
  product_id: number;
  quantity: number;
  ready_by: string;
  refresh_price?: boolean;
  /** Only for a product without a fixed price; the server ignores it for any other. */
  unit_price_cents?: number;
}

export interface OrderInput {
  revision?: number;
  service_date: string;
  deceased: string;
  notes: string;
  military: boolean;
  booking: Booking;
  details: Details;
  items: ItemInput[];
  reason?: string;
  /** On a correction: send the transport again even when nothing in it changed. */
  rebook?: boolean;
  /** Names a new draft on the creating device: a retried create returns that draft (POST /orders/drafts only). */
  client_key?: string;
  /** Book the slot ahead at once (POST /orders/drafts only). */
  reserve?: boolean;
}

export interface CatalogEntry {
  id: number;
  name: string;
  price_cents: number | null;
  free_price?: boolean;
}

export interface Catalog {
  goods: CatalogEntry[];
  services: CatalogEntry[];
  bookings: boolean;
  providers: Provider[];
  /** The contract number the division's next order gets; "" while numbers are typed by hand. */
  next_number: string;
}

export interface Provider {
  id: number;
  name: string;
  archived: boolean;
}

export interface Numbering {
  organisation_id: number;
  organisation_name: string;
  auto: boolean;
  prefix: string;
  next: number;
}

export interface OrderSettings {
  providers: Provider[];
  numbering: Numbering[];
}

export interface BusySpan {
  start: string;
  end: string;
  hold: boolean;
  mine: boolean;
  label: string;
}

export interface PlaceSlots {
  id: number;
  kind: "mourning_house" | "morgue" | "cemetery" | string;
  name: string;
  address: string;
  busy: BusySpan[];
  free_starts: string[];
}

export interface CarSlots {
  id: number;
  plate: string;
  label: string;
  busy: BusySpan[];
}

export interface Availability {
  date: string;
  step_minutes: number;
  ritual_minutes: number;
  trip_minutes: number;
  places: PlaceSlots[];
  cars: CarSlots[];
}

/**
 * An entry of the rituals schedule, whatever it comes from: a placed order, a slot booked ahead, a draft's 20 minutes, a
 * ritual made in the transport form, or another division's use of the hall.
 */
export interface Ritual {
  kind: "order" | "reservation" | "hold" | "transport" | "busy";
  /** 0 when there is no order to open. */
  order_id: number;
  date: string;
  start: string;
  end: string;
  /** 0 while no hall is chosen. */
  place_id: number;
  place: string;
  /** The deceased, or whoever the slot is booked for. */
  deceased: string;
  provider: string;
  contact: string;
  organisation: string;
  status: string;
  status_label: string;
  route: string[];
  cars: string[];
  sum_cents: number;
  items_count: number;
  prepared: string;
  mine: boolean;
  hidden: boolean;
}

export interface Ranged<T> {
  from: string;
  to: string;
  items: T[];
}
