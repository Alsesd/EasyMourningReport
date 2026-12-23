import { expect, it, vi } from "vitest";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { mockFetch } from "@/test/fetchMock";
import type { OrderSettings } from "../types";
import OrderSettingsSection from "./OrderSettingsSection";

const base: OrderSettings = {
  providers: [{ id: 3, name: "Спокій", archived: false }],
  numbering: [{ organisation_id: 1, organisation_name: "Філія А", auto: false, prefix: "", next: 1 }],
};

function show(routes: Record<string, unknown>) {
  const calls = mockFetch({ "GET /api/v1/order-settings": base, ...routes });
  const notify = vi.fn();
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <OrderSettingsSection notify={notify} />
    </QueryClientProvider>,
  );
  return { calls, notify };
}

it("adds a provider and takes one off the list", async () => {
  const { calls } = show({
    "POST /api/v1/order-settings/providers": { ...base, providers: [...base.providers, { id: 4, name: "Пам’ять", archived: false }] },
    "PUT /api/v1/order-settings/providers/3": { ...base, providers: [{ id: 3, name: "Спокій", archived: true }] },
  });
  fireEvent.change(await screen.findByRole("textbox", { name: "Назва нової служби" }), { target: { value: "Пам’ять" } });
  fireEvent.click(screen.getByRole("button", { name: "Додати" }));
  expect(await screen.findByRole("textbox", { name: "Назва служби «Пам’ять»" })).toBeDefined();
  fireEvent.click(screen.getAllByRole("button", { name: "Прибрати зі списку" })[0]);
  expect(await screen.findByText("не пропонується")).toBeDefined();
  expect(calls.filter((c) => c.method !== "GET").map((c) => c.body)).toEqual([{ name: "Пам’ять" }, { name: "Спокій", archived: true }]);
});

it("sets a division's next number before turning numbers on", async () => {
  const { calls } = show({ "PUT /api/v1/order-settings/numbering/1": { ...base, numbering: [{ ...base.numbering[0], auto: true, prefix: "А-", next: 118 }] } });
  const next = await screen.findByRole("textbox", { name: "Наступний номер" });
  fireEvent.change(next, { target: { value: "0" } });
  expect(screen.getByText("Номер — від 1 до 99 999 999.")).toBeDefined();
  fireEvent.change(next, { target: { value: "118" } });
  fireEvent.change(screen.getByRole("textbox", { name: "Перед номером" }), { target: { value: "А-" } });
  fireEvent.click(screen.getByRole("switch", { name: /Філія А/ }));
  await waitFor(() => expect(calls.find((c) => c.method === "PUT")?.body).toEqual({ auto: true, prefix: "А-", next: 118 }));
  expect(await screen.findByText("Наступний договір: № А-118")).toBeDefined();
});
