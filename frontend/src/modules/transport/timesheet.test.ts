import { describe, expect, it } from "vitest";
import {
  busySpans,
  carBlock,
  carryStart,
  cellFree,
  cellSegments,
  clock,
  daySegments,
  freeWindows,
  hourTicks,
  mergeSpans,
  placeInWindow,
  rangeDays,
  spanText,
  toMinutes,
  visibleWindow,
  weekLabel,
  weekStart,
  type BlockDraft,
} from "./timesheet";
import type { ScheduleBooking } from "./types";

const booking = (over: Partial<ScheduleBooking> = {}): ScheduleBooking => ({
  resource: "car:1",
  start: "2026-12-07T09:00",
  end: "2026-12-07T13:00",
  part: "route",
  source: "order",
  id: 1,
  status: "accepted",
  military: false,
  mine: true,
  organisation: "Філія А",
  title: "Іваненко І. І.",
  holds: true,
  ...over,
});

describe("time helpers", () => {
  it("reads and writes times", () => {
    expect(toMinutes("09:30")).toBe(570);
    expect(toMinutes("24:00")).toBeNull();
    expect(toMinutes("9:30")).toBeNull();
    expect(clock(570)).toBe("09:30");
    expect(clock(1440)).toBe("24:00");
    expect(clock(1500)).toBe("01:00");
    expect(spanText({ start: 540, end: 780 })).toBe("09:00–13:00");
    expect(spanText({ start: 1380, end: 1500 })).toBe("23:00–01:00 (наступного дня)");
  });

  it("starts weeks on Monday", () => {
    expect(weekStart("2026-12-07")).toBe("2026-12-07"); // Monday
    expect(weekStart("2026-12-13")).toBe("2026-12-07"); // Sunday
    expect(weekStart("2026-12-10")).toBe("2026-12-07");
    expect(weekStart("2027-01-01")).toBe("2026-12-28");
    expect(rangeDays("2026-12-28", 7)).toEqual(["2026-12-28", "2026-12-29", "2026-12-30", "2026-12-31", "2027-01-01", "2027-01-02", "2027-01-03"]);
  });

  it("labels a week in Ukrainian", () => {
    expect(weekLabel("2026-12-07")).toBe("7–13 грудня 2026");
    expect(weekLabel("2026-11-30")).toBe("30 листопада – 6 грудня 2026");
    expect(weekLabel("2026-12-28")).toBe("28 грудня 2026 – 3 січня 2027");
  });
});

describe("segments and windows", () => {
  it("cuts a block at midnight", () => {
    const cells = cellSegments([booking({ start: "2026-12-07T23:00", end: "2026-12-08T01:00" })]);
    const first = cells.get("car:1|2026-12-07")!;
    const second = cells.get("car:1|2026-12-08")!;
    expect(first.map((s) => [s.start, s.end, s.toAfter])).toEqual([[1380, 1440, true]]);
    expect(second.map((s) => [s.start, s.end, s.fromBefore])).toEqual([[0, 60, true]]);
  });

  it("keeps resources apart and sorts by start", () => {
    const list = [booking({ id: 2, start: "2026-12-07T15:00", end: "2026-12-07T17:00" }), booking(), booking({ resource: "place:3", part: "ritual" })];
    expect(daySegments(list, "car:1", "2026-12-07").map((s) => s.booking.id)).toEqual([1, 2]);
    expect(daySegments(list, "car:1", "2026-12-08")).toEqual([]);
  });

  it("finds busy and free windows, ignoring bookings that no longer hold", () => {
    const segs = daySegments(
      [booking(), booking({ id: 2, start: "2026-12-07T12:00", end: "2026-12-07T14:00" }), booking({ id: 3, start: "2026-12-07T18:00", end: "2026-12-07T20:00", holds: false })],
      "car:1",
      "2026-12-07",
    );
    expect(busySpans(segs)).toEqual([{ start: 540, end: 840 }]);
    expect(freeWindows(segs)).toEqual([
      { start: 360, end: 540 },
      { start: 840, end: 1320 },
    ]);
    expect(freeWindows([])).toEqual([{ start: 360, end: 1320 }]);
  });

  it("free windows stay inside the window", () => {
    const segs = daySegments([booking({ start: "2026-12-07T05:00", end: "2026-12-07T07:00" }), booking({ id: 2, start: "2026-12-07T21:00", end: "2026-12-07T23:30" })], "car:1", "2026-12-07");
    expect(freeWindows(segs)).toEqual([{ start: 420, end: 1260 }]);
    expect(freeWindows(segs, { start: 0, end: 1440 })).toEqual([
      { start: 0, end: 300 },
      { start: 420, end: 1260 },
      { start: 1410, end: 1440 },
    ]);
  });

  it("merges touching spans (exactly back to back is one busy stretch)", () => {
    expect(mergeSpans([{ start: 600, end: 720 }, { start: 480, end: 600 }])).toEqual([{ start: 480, end: 720 }]);
  });

  it("widens the visible window to whole hours", () => {
    expect(visibleWindow([])).toEqual({ start: 360, end: 1320 });
    expect(visibleWindow([{ start: 330, end: 400 }, { start: 1300, end: 1350 }])).toEqual({ start: 300, end: 1380 });
    expect(hourTicks({ start: 360, end: 1320 })).toEqual([360, 600, 840, 1080, 1320]);
    expect(placeInWindow({ start: 540, end: 780 }, { start: 360, end: 1320 })).toEqual({ left: 18.75, width: 25 });
  });

  it("always labels the scale's right edge", () => {
    expect(hourTicks({ start: 360, end: 1440 })).toEqual([360, 600, 840, 1080, 1440]);
    expect(hourTicks({ start: 300, end: 1320 }).at(-1)).toBe(1320);
    expect(hourTicks({ start: 300, end: 1320 })[0]).toBe(300);
    expect(hourTicks({ start: 0, end: 1440 })).toEqual([0, 240, 480, 720, 960, 1200, 1440]);
  });

  it("free time of a cell depends only on that cell", () => {
    expect(cellFree([])).toEqual([{ start: 360, end: 1320 }]);
    const late = cellSegments([booking({ start: "2026-12-07T21:30", end: "2026-12-07T23:30" })]).get("car:1|2026-12-07")!;
    expect(cellFree(late)).toEqual([
      { start: 360, end: 1290 },
      { start: 1410, end: 1440 },
    ]);
  });
});

describe("car block of a draft", () => {
  const draft = (over: Partial<BlockDraft> = {}): BlockDraft => ({
    delivery: { on: true, time: "09:00" },
    ritual: { on: false, time: "" },
    carriers: { on: true, time: "11:00" },
    oneCar: true,
    ...over,
  });

  it("one car holds one block from pickup to the cemetery", () => {
    expect(carBlock(draft())).toEqual([{ part: "route", start: 540, end: 780 }]);
  });

  it("with a ritual the carrying follows it", () => {
    const d = draft({ ritual: { on: true, time: "10:00" }, carriers: { on: true, time: "" } });
    expect(carryStart(d)).toBe(660);
    expect(carBlock(d)).toEqual([{ part: "route", start: 540, end: 780 }]);
    expect(carryStart({ ...d, ritualMinutes: 90 })).toBe(690);
  });

  it("two cars hold a trip each", () => {
    expect(carBlock(draft({ oneCar: false }))).toEqual([
      { part: "delivery", start: 540, end: 660 },
      { part: "carry", start: 660, end: 780 },
    ]);
  });

  it("leaves out unfinished parts and honours the override's typed time", () => {
    expect(carBlock(draft({ delivery: { on: true, time: "09:" } }))).toEqual([{ part: "carry", start: 660, end: 780 }]);
    expect(carBlock(draft({ carriers: { on: false, time: "" } }))).toEqual([{ part: "delivery", start: 540, end: 660 }]);
    const o = draft({ ritual: { on: true, time: "10:00" }, carriers: { on: true, time: "12:00" }, explicitCarry: true, tripMinutes: 60 });
    expect(carBlock(o)).toEqual([{ part: "route", start: 540, end: 780 }]);
  });
});
