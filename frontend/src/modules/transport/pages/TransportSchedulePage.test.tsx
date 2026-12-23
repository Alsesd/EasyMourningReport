import { describe, it, expect, afterEach, vi } from "vitest";
import { fireEvent, render, screen, within } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import TransportSchedulePage, { carryingOrders } from "./TransportSchedulePage";
import { transportApi } from "@/modules/transport/api";
import type { TransportOrderDTO } from "@/platform/api/types";

const carry = (id: number, time: string, over: Partial<TransportOrderDTO> = {}): TransportOrderDTO => ({
  id, organisation: { id: 1, name: "Філія А" }, service_date: "2026-11-06", deceased: `Покійний ${id}`, notes: "", same_car: true, military: false, status: "accepted",
  reply_note: "", delivery: null, sort_time: time, submitted_by: "x", created_at: "", updated_at: "", can_edit: false, next_statuses: [], events: [], ritual: null, trip_minutes: 120, car_bookings: [], can_override: false,
  carriers: { car_number: "АА 1", departure: `Адреса ${id}`, count: 4, time, cemetery_number: "3", stops: ["Церква"], bearers: ["Петренко О.", "Коваль І."], final: null, time_from_ritual: false }, ...over,
});

describe("carrying schedule", () => {
  afterEach(() => vi.restoreAllMocks());

  it("keeps carrying orders only, earliest carrying time first", () => {
    const rows = carryingOrders([
      carry(1, "14:00"),
      carry(2, "09:30"),
      carry(3, "10:00", { status: "rejected" }),
      carry(4, "11:00", { status: "cancelled" }),
      carry(5, "08:00", { carriers: null }),
      carry(6, "11:20", { status: "bumped" }),
    ]);
    expect(rows.map((o) => o.id)).toEqual([2, 1]);
  });

  it("keeps a failed schedule out of print and retries the same day", async () => {
    const orders = vi.spyOn(transportApi, "orders").mockRejectedValueOnce(new Error("Недоступно")).mockResolvedValue([carry(1, "11:00")]);
    render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <MemoryRouter initialEntries={["/admin/transport/schedule?date=2026-11-06"]}>
          <TransportSchedulePage />
        </MemoryRouter>
      </QueryClientProvider>,
    );
    expect((await screen.findByRole("alert")).textContent).toContain("Недоступно");
    expect(screen.queryByText("На цей день виносів немає.")).toBeNull();
    const print = screen.getByRole("button", { name: /Друкувати/ }) as HTMLButtonElement;
    expect(print.disabled).toBe(true);
    fireEvent.click(screen.getByRole("button", { name: "Спробувати знову" }));
    await screen.findAllByText("Покійний 1");
    expect(orders).toHaveBeenLastCalledWith({ date: "2026-11-06" });
    expect(print.disabled).toBe(false);
  });

  it("prints who carries where and when, and flags a missing crew", async () => {
    vi.spyOn(transportApi, "orders").mockResolvedValue([carry(1, "14:00"), carry(2, "09:30", { carriers: { car_number: "АА 1", departure: "Адреса 2", count: 6, time: "09:30", cemetery_number: "", stops: ["Дім жалоби"], bearers: [], final: { kind: "cremation", place_id: 5, place: "Морг №1" }, time_from_ritual: false } })]);
    render(
      <QueryClientProvider client={new QueryClient()}>
        <MemoryRouter initialEntries={["/admin/transport/schedule?date=2026-11-06"]}>
          <TransportSchedulePage />
        </MemoryRouter>
      </QueryClientProvider>,
    );
    const rows = await screen.findAllByRole("row");
    expect(within(rows[1]).getByText("Покійний 2")).toBeDefined();
    expect(within(rows[1]).getByText("Носіїв ще не призначено")).toBeDefined();
    expect(within(rows[2]).getByText("Петренко О.")).toBeDefined();
    expect(within(rows[2]).getByText(/Церква/)).toBeDefined();
    // The final point: a morgue for cremation, or the old free-text cemetery number.
    expect(within(rows[1]).getByText("Кремація: Морг №1")).toBeDefined();
    expect(within(rows[2]).getByText("Кладовище № 3")).toBeDefined();
    expect(screen.getByRole("columnheader", { name: "Прощання" })).toBeDefined();
    // The same carryings as cards for a phone, in the same order.
    const cards = within(screen.getByRole("list", { name: "Схема виносу на день" })).getAllByRole("listitem");
    expect(cards.map((c) => c.textContent)).toEqual([expect.stringContaining("Покійний 2"), expect.stringContaining("Покійний 1")]);
    expect(within(cards[0]).getByText(/Носіїв ще не призначено/)).toBeDefined();
    expect(screen.getByRole("button", { name: /Друкувати/ })).toBeDefined();
  });
});
