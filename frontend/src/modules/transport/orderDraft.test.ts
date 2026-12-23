import { describe, expect, it } from "vitest";
import { busyThatDay, draftFrom, draftProblems, toInput, type Draft } from "./orderDraft";
import { carBusyLines } from "./components/OrderCard";
import { overlaps } from "@/modules/transport/timesheet";
import { uk } from "@/modules/transport/i18n";
import type { Place, Schedule } from "@/modules/transport/types";
import type { TransportOrderDTO } from "@/platform/api/types";

const t = uk.transport;
const day = "2026-12-07";
const places: Place[] = [{ id: 4, kind: "mourning_house", name: "Зал «Світлиця»", address: "", note: "", active: true }];

/** A complete desk draft: delivery 20:00, a ritual at the hall, carriers in the same car. */
function deskDraft(ritualTime: string, carriers = true): Draft {
  const d = draftFrom(day);
  return {
    ...d,
    deceased: "Петренко П. П.",
    carId: 1,
    delivery: { ...d.delivery, departure: "вул. Квітуча, 5", time: "20:00" },
    ritual: { on: true, placeId: 4, time: ritualTime },
    carriers: { ...d.carriers, on: carriers, finalPlaceId: 7 },
  };
}

describe("draftProblems: a carrying past midnight", () => {
  it("refuses a 23:00 ritual with carriers (the carrying would start at 24:00)", () => {
    expect(draftProblems(deskDraft("23:00"))).toEqual([t.carryPastMidnight]);
  });

  it("lets a ritual without carriers end at exactly midnight", () => {
    expect(draftProblems(deskDraft("23:00", false))).toEqual([]);
  });

  it("accepts a ritual that ends before midnight", () => {
    expect(draftProblems(deskDraft("22:59"))).toEqual([]);
    expect(toInput(deskDraft("22:59"), [], places).carriers?.time).toBe("23:59");
  });

  it("never sends 24:00 as the carrying time", () => {
    expect(toInput(deskDraft("23:00"), [], places).carriers?.time).toBe("");
  });
});

describe("busyThatDay", () => {
  const schedule: Schedule = {
    from: day, to: "2026-12-08", trip_minutes: 120, ritual_minutes: 60, resources: [],
    bookings: [
      { resource: "car:1", start: "2026-12-08T00:30", end: "2026-12-08T02:30", part: "route", source: "order", id: 5, status: "accepted", military: false, mine: false, organisation: "", title: "", holds: true },
      { resource: "car:1", start: "2026-12-08T10:00", end: "2026-12-08T12:00", part: "route", source: "order", id: 6, status: "accepted", military: false, mine: false, organisation: "", title: "", holds: true },
    ],
  };

  it("adds the next day's bookings a draft past midnight runs into", () => {
    const busy = busyThatDay(schedule, "car:1", day, undefined, 1500);
    expect(busy).toEqual([{ start: 1470, end: 1590 }]);
    expect(busy.some((b) => overlaps({ start: 1380, end: 1500 }, b))).toBe(true);
  });

  it("stays on the day itself otherwise", () => {
    expect(busyThatDay(schedule, "car:1", day)).toEqual([]);
    expect(busyThatDay(schedule, "car:1", day, undefined, 1320)).toEqual([]);
  });
});

describe("carBusyLines", () => {
  const order = (status: string) =>
    ({
      service_date: day,
      status,
      car_bookings: [{ car_number: "АА 1111 АА", car_id: 1, start: `${day}T09:00`, end: `${day}T13:00`, part: "route" }],
    }) as unknown as TransportOrderDTO;

  it("says the car is busy only while the order holds it", () => {
    for (const s of ["submitted", "accepted", "in_progress"]) expect(carBusyLines(order(s))).toEqual(["Авто зайняте 09:00–13:00"]);
    for (const s of ["bumped", "cancelled", "rejected", "done"]) expect(carBusyLines(order(s))).toEqual([]);
  });
});

describe("transportError", () => {
  it("gives the busy fallback for a 409 without a detail and the server's own text otherwise", async () => {
    const { transportError } = await import("@/modules/transport/errors");
    const { ApiError, statusMessage } = await import("@/platform/api/client");
    expect(transportError(new ApiError(statusMessage(409), 409))).toBe(t.carBusyFallback);
    expect(transportError(new ApiError("Зал уже зайнятий: 15:00–16:00", 409))).toBe("Зал уже зайнятий: 15:00–16:00");
  });
});
