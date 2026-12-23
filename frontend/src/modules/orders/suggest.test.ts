import { describe, expect, it } from "vitest";
import { suggest } from "./suggest";

const names = ["Автобус", "Автокатафалк", "Доставка предм. ритуал. належнос.", "Копка могили дитяча", "Копка могили вручну", "Оформлення договору замовлення", "Перенесення труни з тілом, 4 ос.", "Супровід оркестру"];
const services = names.map((name, i) => ({ id: i + 1, name, price_cents: 100 }));
const goods = ["Вінок", "Стрічка", "Табличка тимчасова", "Труна", "Хрест"].map((name, i) => ({ id: i + 20, name, price_cents: 100 }));
const of = (list: { name: string }[]) => list.map((p) => p.name);

describe("suggest", () => {
  it("offers the services in the order of the paper list, one of a kind", () => {
    expect(of(suggest("service", services, [], 5))).toEqual(["Оформлення договору замовлення", "Копка могили вручну", "Автокатафалк", "Доставка предм. ритуал. належнос.", "Перенесення труни з тілом, 4 ос."]);
  });
  it("starts the goods with the coffin, the sign and the cross", () => {
    expect(of(suggest("goods", goods, [], 3))).toEqual(["Труна", "Табличка тимчасова", "Хрест"]);
  });
  it("offers the least expensive variant", () => {
    const coffins = [{ id: 1, name: "Труна дубова", price_cents: 900 }, { id: 2, name: "Труна соснова", price_cents: 300 }, { id: 3, name: "Труна дитяча", price_cents: 100 }, { id: 4, name: "Труна без ціни", price_cents: null }];
    expect(of(suggest("goods", coffins, [], 3))).toEqual(["Труна соснова"]);
  });
  it("leaves out what the order has, every variant of it, and goes on with the rest", () => {
    const has = [{ product_id: 4, name: "Копка могили дитяча" }, { product_id: 6, name: "Оформлення договору замовлення" }];
    expect(of(suggest("service", services, has, 9))).toEqual(["Автокатафалк", "Доставка предм. ритуал. належнос.", "Перенесення труни з тілом, 4 ос.", "Автобус", "Супровід оркестру"]);
  });
});
