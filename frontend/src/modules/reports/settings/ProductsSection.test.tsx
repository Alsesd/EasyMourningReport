import { describe, it, expect, beforeEach, vi } from "vitest";
import { render, screen, fireEvent, waitFor, within } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import ProductsSection from "./ProductsSection";
import { reportsApi } from "@/modules/reports/api";
import type { ProductDTO } from "@/platform/api/types";

const product = (over: Partial<ProductDTO>): ProductDTO => ({ id: 1, name: "Вінок", price_cents: 10000, active: true, archived: false, kind: "goods", used_count: 0, month_prices_cents: [], ...over }) as ProductDTO;

function renderSection(client = new QueryClient({ defaultOptions: { queries: { retry: false } } })) {
  return render(
    <QueryClientProvider client={client}>
      <ProductsSection notify={() => {}} />
    </QueryClientProvider>,
  );
}

describe("ProductsSection", () => {
  beforeEach(() => vi.restoreAllMocks());

  it("an activated product shows as active with nothing left to save", async () => {
    let list = [product({ id: 2, name: "Свічка", active: false })];
    vi.spyOn(reportsApi, "products").mockImplementation(() => Promise.resolve(list));
    const update = vi.spyOn(reportsApi, "updateProduct").mockImplementation(async (id, p) => {
      list = [product({ id, name: p.name, active: p.active })];
      return list[0];
    });
    renderSection();
    fireEvent.click(await screen.findByRole("button", { name: "Активувати" }));
    await waitFor(() => expect(update).toHaveBeenCalledTimes(1));
    const section = await screen.findByRole("region", { name: "Активні товари (1)" });
    const box = within(section).getByRole("checkbox", { name: "Активний" }) as HTMLInputElement;
    expect(box.checked).toBe(true);
    expect(within(section).queryByRole("button", { name: "Зберегти" })).toBeNull();
  });

  it("marks a product as a service and saves the kind with the product", async () => {
    let list = [product({ id: 4, name: "Бальзамування" })];
    vi.spyOn(reportsApi, "products").mockImplementation(() => Promise.resolve(list));
    const update = vi.spyOn(reportsApi, "updateProduct").mockImplementation(async (id, p) => {
      list = [product({ id, name: p.name, active: p.active, kind: p.kind })];
      return list[0];
    });
    renderSection();
    const kind = (await screen.findByRole("combobox", { name: "Тип: Бальзамування" })) as HTMLSelectElement;
    expect(kind.value).toBe("goods");
    fireEvent.change(kind, { target: { value: "service" } });
    fireEvent.click(screen.getByRole("button", { name: "Зберегти" }));
    await waitFor(() => expect(update).toHaveBeenCalledWith(4, { name: "Бальзамування", price: "100.00", active: true, kind: "service" }));
    await waitFor(() => expect(screen.queryByRole("button", { name: "Зберегти" })).toBeNull());
  });

  it("creates a position without a fixed price", async () => {
    vi.spyOn(reportsApi, "products").mockResolvedValue([product({ id: 9, name: "Доплата", price_cents: 100, kind: "service", free_price: true })]);
    const create = vi.spyOn(reportsApi, "createProduct").mockResolvedValue(product({ id: 9, name: "Доплата", kind: "service", free_price: true }));
    renderSection();
    expect(await screen.findByRole("button", { name: /Вільна ціна.*Змінити/ })).toBeDefined();
    fireEvent.click(screen.getByRole("button", { name: "Створити товар" }));
    fireEvent.change(screen.getByLabelText("Назва товару"), { target: { value: "Доплата" } });
    fireEvent.click(screen.getByRole("checkbox", { name: "Вільна ціна" }));
    fireEvent.click(screen.getByRole("button", { name: "Додати товар" }));
    await waitFor(() => expect(create).toHaveBeenCalledWith({ name: "Доплата", kind: "goods", free_price: true }));
  });

  it("gives a position a fixed price again only with a price", async () => {
    vi.spyOn(reportsApi, "products").mockResolvedValue([product({ id: 9, name: "Доплата", price_cents: 100, free_price: true })]);
    const update = vi.spyOn(reportsApi, "updateProduct").mockResolvedValue(product({ id: 9, name: "Доплата", price_cents: 50000 }));
    renderSection();
    fireEvent.click(await screen.findByRole("button", { name: /Вільна ціна.*Змінити/ }));
    fireEvent.click(screen.getByRole("checkbox", { name: "Вільна ціна: Доплата" }));
    const save = screen.getByRole("button", { name: "Зберегти ціну" }) as HTMLButtonElement;
    expect(save.disabled).toBe(true);
    fireEvent.change(screen.getByLabelText("Нова ціна за одиницю:"), { target: { value: "500" } });
    fireEvent.click(save);
    await waitFor(() => expect(update).toHaveBeenCalledWith(9, { name: "Доплата", price: "500", active: true, kind: "goods", free_price: false }));
  });

  it("creates a service when the new product's kind is set", async () => {
    vi.spyOn(reportsApi, "products").mockResolvedValue([]);
    const create = vi.spyOn(reportsApi, "createProduct").mockResolvedValue(product({ id: 9, name: "Катафалк", kind: "service" }));
    renderSection();
    fireEvent.click(await screen.findByRole("button", { name: "Створити товар" }));
    fireEvent.change(screen.getByLabelText("Назва товару"), { target: { value: "Катафалк" } });
    fireEvent.change(screen.getByLabelText("Ціна (грн)"), { target: { value: "1500" } });
    fireEvent.change(screen.getByLabelText("Тип"), { target: { value: "service" } });
    fireEvent.click(screen.getByRole("button", { name: "Додати товар" }));
    await waitFor(() => expect(create).toHaveBeenCalledWith({ name: "Катафалк", price: "1500", kind: "service" }));
  });

  it("shows another admin's rename instead of a stale local name", async () => {
    let list = [product({ name: "Вінок" })];
    vi.spyOn(reportsApi, "products").mockImplementation(() => Promise.resolve(list));
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    renderSection(client);
    const input = (await screen.findByRole("textbox", { name: "Назва товару: Вінок" })) as HTMLInputElement;
    expect(input.value).toBe("Вінок");
    list = [product({ name: "Вінок великий" })];
    await client.invalidateQueries({ queryKey: ["adminProducts"] });
    const renamed = (await screen.findByRole("textbox", { name: "Назва товару: Вінок великий" })) as HTMLInputElement;
    expect(renamed.value).toBe("Вінок великий");
    expect(screen.queryByRole("button", { name: "Зберегти" })).toBeNull();
  });

  it("names its controls for screen readers", async () => {
    vi.spyOn(reportsApi, "products").mockResolvedValue([product({ id: 1, name: "Вінок" }), product({ id: 2, name: "Свічка", active: false })]);
    renderSection();
    expect(await screen.findByRole("button", { name: "Видалити / в архів: Вінок" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Видалити / в архів: Свічка" })).toBeTruthy();
    expect(screen.getByRole("searchbox", { name: "Пошук товарів за назвою" })).toBeTruthy();
    expect(screen.getByRole("textbox", { name: "Назва товару: Вінок" })).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Створити товар" }));
    expect(screen.getByLabelText("Назва товару")).toBeTruthy();
    expect(screen.getByLabelText("Ціна (грн)")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: /Змінити/ }));
    expect(screen.getByLabelText("Нова ціна за одиницю:")).toBeTruthy();
  });

  it("says a failed load is a failure, not an empty catalogue, and retries", async () => {
    const products = vi.spyOn(reportsApi, "products").mockRejectedValue(new Error("boom"));
    renderSection();
    expect((await screen.findByRole("alert")).textContent).toContain("boom");
    expect(screen.queryByText("Активних товарів немає.")).toBeNull();
    products.mockResolvedValue([product({})]);
    fireEvent.click(screen.getByRole("button", { name: "Спробувати знову" }));
    expect(await screen.findByRole("textbox", { name: "Назва товару: Вінок" })).toBeTruthy();
  });
});
