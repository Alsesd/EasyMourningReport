import { describe, expect, it, vi, beforeEach } from "vitest";
import { fireEvent, render, screen } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { AssignmentForm } from "./AssignmentForm";
import { transportApi } from "@/modules/transport/api";
import type { TransportOrderDTO } from "@/platform/api/types";

const order = (ritualTime: string): TransportOrderDTO =>
  ({
    id: 1, organisation: { id: 3, name: "Філія А" }, service_date: "2026-12-07", deceased: "Іваненко І. І.", notes: "", same_car: true, military: false,
    status: "submitted", reply_note: "",
    delivery: { car_number: "АА 1111 АА", car_id: 1, departure: "Дім", time: "20:00", destination: "Зал", stops: [] },
    carriers: { car_number: "АА 1111 АА", car_id: 1, departure: "Зал", count: 6, time: "", cemetery_number: "", stops: [], bearers: [], final: null, time_from_ritual: true },
    ritual: { place_id: 4, place: "Зал «Світлиця»", place_kind: "mourning_house", time: ritualTime, minutes: 60 },
    sort_time: "20:00", submitted_by: "", created_at: "", updated_at: "", can_edit: true, next_statuses: [], events: [], trip_minutes: 120, car_bookings: [], can_override: false,
  }) as unknown as TransportOrderDTO;

const cars = [{ id: 1, plate: "АА1111АА", display: "АА 1111 АА", nonstandard: false, label: "", active: true }];

function renderForm(o: TransportOrderDTO) {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={client}>
      <AssignmentForm order={o} cars={cars} onDone={() => {}} />
    </QueryClientProvider>,
  );
}

describe("AssignmentForm", () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    vi.spyOn(transportApi, "places").mockResolvedValue({ items: [] });
  });

  it("refuses a ritual that would push the carrying to midnight and never shows «24:00»", async () => {
    const assign = vi.spyOn(transportApi, "assign").mockResolvedValue(order("23:00"));
    renderForm(order("23:00"));
    expect(screen.queryByText(/24:00/)).toBeNull();
    expect(screen.getByText(/має бути до півночі/)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Зберегти" }));
    expect((await screen.findByRole("status")).textContent).toMatch(/має бути до півночі/);
    expect(assign).not.toHaveBeenCalled();
  });

  it("shows the carrying time right after an earlier ritual", () => {
    renderForm(order("22:00"));
    expect(screen.getByText("Винос о 23:00 — одразу після прощання")).toBeTruthy();
  });
});
