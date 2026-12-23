import { describe, expect, it } from "vitest";
import { addProduct, emptyForm, emptyTrip, holdable, mergeSaved, sums, toInput, tripWindow, type OrderForm } from "./draft";
import type { Order } from "./types";

const wreath = { id: 7, name: "Вінок", price_cents: 25000 };
const service = { id: 9, name: "Оформлення залу", price_cents: 100000 };

function serverOrder(items: { id: number; product_id: number }[]): Order {
  return {
    items: items.map((i) => ({
      id: i.id,
      kind: "goods",
      product_id: i.product_id,
      name: "Вінок",
      unit_price_cents: 25000,
      quantity: 1,
      ready_by: "",
      prepared_at: 0,
      prepared_by: "",
      sum_cents: 25000,
      catalog_price_cents: 25000,
      free_price: false,
      due: "",
      overdue: false,
    })),
  } as unknown as Order;
}

describe("order form model", () => {
  it("adds a product once and counts it up when chosen again", () => {
    let f = addProduct(emptyForm("2026-12-20"), wreath, "goods");
    f = addProduct(f, wreath, "goods");
    expect(f.lines).toHaveLength(1);
    expect(f.lines[0].quantity).toBe(2);
  });

  it("splits the sums into goods and services", () => {
    const f = addProduct(addProduct(emptyForm("2026-12-20"), wreath, "goods"), service, "service");
    expect(sums(f.lines)).toEqual({ goods: 25000, services: 100000, total: 125000 });
  });

  it("sends lines without client keys and asks for a price refresh only when set", () => {
    const f = addProduct(emptyForm("2026-12-20"), wreath, "goods");
    const input = toInput({ ...f, lines: [{ ...f.lines[0], refresh_price: true }] }, 3);
    expect(input.revision).toBe(3);
    expect(input.items).toEqual([{ id: 0, product_id: 7, quantity: 1, ready_by: "", refresh_price: true }]);
  });

  it("gives new lines their server ids even when the desk added more meanwhile", () => {
    const sent = addProduct(emptyForm("2026-12-20"), wreath, "goods");
    const keys = sent.lines.map((l) => l.key);
    // While the save ran, a service was added (not sent yet).
    const now: OrderForm = addProduct(sent, service, "service");
    const merged = mergeSaved(now, keys, serverOrder([{ id: 41, product_id: 7 }]));
    expect(merged.lines.map((l) => l.id)).toEqual([41, 0]);
    // The next save sends the wreath as an update and the service as new: no duplicate.
    expect(toInput(merged).items.map((i) => i.id)).toEqual([41, 0]);
  });

  it("does not move an id onto a line whose product changed meanwhile", () => {
    const sent = addProduct(emptyForm("2026-12-20"), wreath, "goods");
    const keys = sent.lines.map((l) => l.key);
    const swapped: OrderForm = { ...sent, lines: [{ ...sent.lines[0], product_id: 8 }] };
    expect(mergeSaved(swapped, keys, serverOrder([{ id: 41, product_id: 7 }])).lines[0].id).toBe(0);
  });

  it("can hold once a hall has a time or a car is chosen", () => {
    const f = emptyForm("2026-12-20");
    expect(holdable(f.booking)).toBe(false);
    expect(holdable({ ...f.booking, ritual: { place_id: 1, start: "" } })).toBe(false);
    expect(holdable({ ...f.booking, ritual: { place_id: 1, start: "10:00" } })).toBe(true);
  });

  it("puts the carriers after the ritual", () => {
    const b = { ...emptyForm("2026-12-20").booking, ritual: { place_id: 1, start: "10:00" } };
    expect(tripWindow(b, "carriers", 120, 60)).toEqual([720, 780]);
    expect(tripWindow(b, "delivery", 120, 60)).toBeNull();
  });

  it("takes one car for both parts as one block, as the server does", () => {
    const trip = { ...emptyTrip(), car_id: 5 };
    const b = { ...emptyForm("2026-12-20").booking, ritual: { place_id: 1, start: "12:00" }, delivery: { ...trip, time: "08:00" }, carriers: trip };
    expect(tripWindow(b, "delivery", 60, 120)).toEqual([480, 900]);
    expect(tripWindow({ ...b, carriers: { ...trip, car_id: 0 }, same_car: true }, "delivery", 60, 120)).toEqual([480, 900]);
    expect(tripWindow({ ...b, carriers: { ...trip, car_id: 6 } }, "delivery", 60, 120)).toEqual([480, 600]);
  });
});
