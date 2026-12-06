import { describe, it, expect, beforeEach, vi } from "vitest";
import { render, screen, fireEvent, waitFor, within } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import ProductsSection from "./ProductsSection";
import { reportsApi } from "@/modules/reports/api";
import type { ProductDTO } from "@/platform/api/types";

const product = (over: Partial<ProductDTO>): ProductDTO => ({ id: 1, name: "Вінок", price_cents: 10000, active: true, archived: false, used_count: 0, month_prices_cents: [], ...over }) as ProductDTO;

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
