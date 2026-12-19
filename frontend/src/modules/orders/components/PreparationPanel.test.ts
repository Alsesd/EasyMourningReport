import { describe, expect, it } from "vitest";
import type { Order, OrderItem } from "../types";
import { groupByDue } from "./PreparationPanel";

const item = (id: number, o: Partial<OrderItem>): OrderItem => ({ id, kind: "goods", name: `n${id}`, quantity: 1, due: "", overdue: false, prepared_at: 0, ...o }) as OrderItem;
const order = (id: number, items: OrderItem[]): Order => ({ id, items }) as Order;

describe("groupByDue", () => {
  it("puts overdue lines first, then by time, no-time last; services are skipped", () => {
    const groups = groupByDue([
      order(1, [item(1, { due: "14:00" }), item(2, { due: "09:30" }), item(3, {}), item(4, { due: "08:00", overdue: true }), item(5, { kind: "service" })]),
      order(2, [item(6, { due: "09:30" })]),
    ]);
    expect(groups.map((g) => g.key)).toEqual(["overdue", "09:30", "14:00", "~"]);
    expect(groups[1]?.lines.map((l) => l.item.id)).toEqual([2, 6]);
  });

  it("does not mark a ticked line overdue", () => {
    const groups = groupByDue([order(1, [item(1, { due: "08:00", overdue: true, prepared_at: 5 })])]);
    expect(groups.map((g) => g.key)).toEqual(["08:00"]);
  });
});
