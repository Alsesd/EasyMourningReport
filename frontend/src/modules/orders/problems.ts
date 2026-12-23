/** What keeps an order from being placed or corrected, as problems on fields, and the way to such a field. */

import { errorCode } from "./api";
import type { Problem } from "./types";

/** The form field a refused resource belongs to (the server's codes busy_ritual, busy_delivery, busy_carriers). */
function busyField(code: string, sameCar: boolean): string | null {
  switch (code) {
    case "busy_ritual":
      return "booking.ritual.start";
    case "busy_delivery":
      return "booking.delivery.car_id";
    case "busy_carriers":
      return sameCar ? "booking.delivery.car_id" : "booking.carriers.car_id";
    default:
      return null;
  }
}

/** A refusal as problems: the field errors of a 422, or the taken hall or car of a 409; empty for anything else. */
export function problemsOf(err: unknown, sameCar = false): Problem[] {
  const field = busyField(errorCode(err), sameCar);
  if (field) return [{ field, message: (err as Error).message }];
  const data = (err as { data?: { errors?: { loc?: (string | number)[]; msg?: string }[] } }).data;
  return (data?.errors ?? []).map((e) => ({ field: (e.loc ?? []).slice(1).join("."), message: e.msg ?? "" }));
}

const controls: Record<string, string> = {
  service_date: "field-service_date",
  deceased: "field-deceased",
  "details.customer": "field-customer",
  "details.contract_no": "field-contract_no",
  "details.certificate": "field-certificate",
  "details.signer": "field-signer",
  "details.cemetery_id": "field-cemetery",
  "details.burial_time": "field-burial_time",
  "details.service_address": "field-service_address",
  items: "services-title",
  booking: "booking-title",
  "booking.ritual.place_id": "ritual-place",
  "booking.ritual.start": "ritual-starts",
  "booking.delivery.departure": "delivery-place",
  "booking.delivery.time": "delivery-time",
  "booking.delivery.destination": "delivery-destination",
  "booking.delivery.car_id": "delivery-car",
  "booking.carriers.count": "carriers-count",
  "booking.carriers.final": "carriers-place",
  "booking.carriers.time": "carriers-time",
  "booking.carriers.car_id": "carriers-car",
};

/** Brings a problem's field into view and focuses it; a field without its own id leads to the first marked one. */
export function goToField(field: string) {
  // After the render that shows the field's step.
  setTimeout(() => {
    const el = document.getElementById(controls[field] ?? "") ?? document.querySelector<HTMLElement>('[aria-invalid="true"]');
    el?.scrollIntoView?.({ block: "center" });
    // A group of choices (start times, bearers) is known by its label: focus its first choice.
    const choice = el?.tagName === "INPUT" || el?.tagName === "SELECT" ? null : document.querySelector<HTMLElement>(`[aria-labelledby="${el?.id}"] [role="radio"]:not(:disabled)`) ?? el?.querySelector<HTMLElement>("button, input");
    (choice ?? el)?.focus({ preventScroll: true });
  }, 0);
}
