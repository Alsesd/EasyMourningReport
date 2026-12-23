import { describe, it, expect, vi } from "vitest";
import { render, screen, fireEvent, within } from "@testing-library/react";
import { DayPicker, stripStart } from "./DayPicker";
import { monthWeeks, parseDay } from "./days";
import { TimeField, completeTime, maskTime, isValidTime } from "./TimeField";
import { TimeGrid, timesBetween } from "./TimeGrid";
import { formatDayReadable, formatDayShort, shiftDay } from "@/platform/i18n";

const labels = { previous: "Попередній день", next: "Наступний день", day: "День", today: "Сьогодні" };

describe("day helpers", () => {
  it("shifts across month and year ends", () => {
    expect(shiftDay("2026-11-30", 1)).toBe("2026-12-01");
    expect(shiftDay("2026-01-01", -1)).toBe("2025-12-31");
    expect(shiftDay("2028-02-28", 1)).toBe("2028-02-29");
  });
  it("formats in Ukrainian", () => {
    expect(formatDayReadable("2026-11-06")).toMatch(/листопада/);
    expect(formatDayShort("2026-11-08")).toBe("нд, 8 лист.");
  });
  it("starts the strip at today, or near a day that is out of its reach", () => {
    expect(stripStart("2026-11-10", "2026-11-06")).toBe("2026-11-06");
    expect(stripStart("2026-12-24", "2026-11-06")).toBe("2026-12-21");
    expect(stripStart("2026-11-01", "2026-11-06")).toBe("2026-10-29");
  });
  it("lays a month out in weeks from Monday", () => {
    const weeks = monthWeeks("2026-11"); // 1 November 2026 is a Sunday
    expect(weeks[0]).toEqual(["2026-10-26", "2026-10-27", "2026-10-28", "2026-10-29", "2026-10-30", "2026-10-31", "2026-11-01"]);
    expect(weeks.at(-1)).toContain("2026-11-30");
    expect(weeks).toHaveLength(6);
    expect(monthWeeks("2027-02")).toHaveLength(4);
  });
  it("reads a day as people type it", () => {
    const today = "2026-12-23";
    expect(parseDay("28", today)).toBe("2026-12-28");
    expect(parseDay("5", today)).toBe("2027-01-05");
    expect(parseDay("5.1", today)).toBe("2027-01-05");
    expect(parseDay("24/12", today)).toBe("2026-12-24");
    expect(parseDay("0501", today)).toBe("2027-01-05");
    expect(parseDay("08.11.26", today)).toBe("2026-11-08");
    expect(parseDay("08112026", today)).toBe("2026-11-08");
    for (const bad of ["", "31.2", "31.02.2027", "abc", "40", "0", "1.13"]) expect(parseDay(bad, today)).toBe("");
  });
});

describe("DayPicker", () => {
  it("steps one day with the arrows", () => {
    const onChange = vi.fn();
    render(<DayPicker value="2026-11-06" onChange={onChange} labels={labels} />);
    fireEvent.click(screen.getByRole("button", { name: "Наступний день" }));
    fireEvent.click(screen.getByRole("button", { name: "Попередній день" }));
    expect(onChange).toHaveBeenNthCalledWith(1, "2026-11-07");
    expect(onChange).toHaveBeenNthCalledWith(2, "2026-11-05");
  });
  it("opens a calendar: a press, a typed day or the arrow keys choose", () => {
    const onChange = vi.fn();
    render(<DayPicker compact value="2026-11-06" onChange={onChange} labels={labels} />);
    const open = () => fireEvent.click(screen.getByRole("button", { name: /^День: / }));
    open();
    fireEvent.click(screen.getByRole("button", { name: formatDayReadable("2026-11-20") }));
    expect(onChange).toHaveBeenLastCalledWith("2026-11-20");
    open();
    fireEvent.click(screen.getByRole("button", { name: "Наступний місяць" }));
    fireEvent.change(screen.getByLabelText("Вписати дату"), { target: { value: "31.02.2027" } });
    fireEvent.keyDown(screen.getByLabelText("Вписати дату"), { key: "Enter" });
    expect(screen.getByRole("alert").textContent).toContain("Такого дня немає");
    fireEvent.keyDown(screen.getByRole("grid"), { key: "ArrowDown" });
    expect(document.activeElement?.getAttribute("data-day")).toBe("2026-12-13");
  });
  it("puts two weeks in sight as a strip, with counts", () => {
    const onChange = vi.fn();
    render(<DayPicker strip start="2026-11-06" value="2026-11-06" onChange={onChange} labels={labels} marks={new Map([["2026-11-08", 3]])} />);
    fireEvent.click(screen.getByRole("button", { name: `${formatDayReadable("2026-11-08")}, 3` }));
    expect(onChange).toHaveBeenCalledWith("2026-11-08");
    expect(within(screen.getByRole("list", { name: "День" })).getAllByRole("button")).toHaveLength(14);
  });
});

describe("DayPicker on a phone", () => {
  it("uses the short day so «сьогодні» fits between the arrows", () => {
    vi.stubGlobal("matchMedia", (q: string) => ({ matches: false, media: q, addEventListener: () => {}, removeEventListener: () => {} }));
    render(<DayPicker value="2026-11-08" onChange={() => {}} labels={labels} />);
    expect(screen.getByRole("button", { name: /^День: нд, 8 лист\./ })).toBeDefined();
    vi.unstubAllGlobals();
  });
});

describe("TimeField", () => {
  it("masks input as 24-hour time", () => {
    expect(maskTime("0930")).toBe("09:30");
    expect(maskTime("09:3")).toBe("09:3");
    expect(maskTime("ab12cd345")).toBe("12:34");
    expect(["9", "930", "25", "12", "1"].map(maskTime)).toEqual(["09", "09:30", "02:5", "12", "1"]);
    expect(["9", "09", "09:3", "12:", "", "2x"].map(completeTime)).toEqual(["09:00", "09:00", "09:30", "12:00", "", "2x"]);
    expect(isValidTime("09:30")).toBe(true);
    expect(isValidTime("24:00")).toBe(false);
    expect(isValidTime("9:30")).toBe(false);
  });
  it("reports masked values", () => {
    const onChange = vi.fn();
    render(<TimeField value="" onChange={onChange} aria-label="Час" />);
    fireEvent.change(screen.getByLabelText("Час"), { target: { value: "1445" } });
    expect(onChange).toHaveBeenCalledWith("14:45");
  });
  it("completes a bare hour when the field is left, and offers a list", () => {
    const onChange = vi.fn();
    render(<TimeField value="09" onChange={onChange} aria-label="Час" />);
    fireEvent.blur(screen.getByLabelText("Час"));
    expect(onChange).toHaveBeenLastCalledWith("09:00");
    fireEvent.click(screen.getByRole("button", { name: "Оберіть час: Час" }));
    fireEvent.click(screen.getByRole("radio", { name: "12:30" }));
    expect(onChange).toHaveBeenLastCalledWith("12:30");
  });
});

describe("TimeGrid", () => {
  it("keeps the rare hours folded until they are asked for, chosen or all there is", () => {
    const { rerender } = render(<TimeGrid label="Час" times={timesBetween("06:00", "20:00")} value="" onChange={() => {}} />);
    expect(screen.queryByRole("radio", { name: "18:00" })).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: /Рано-вранці та ввечері/ }));
    expect(screen.getByRole("radio", { name: "18:00" })).toBeDefined();
    rerender(<TimeGrid key="b" label="Час" times={["06:30", "10:00", "18:00"]} value="18:00" onChange={() => {}} />);
    expect(screen.getByRole("radio", { name: "18:00" }).getAttribute("aria-checked")).toBe("true");
    expect(screen.queryByRole("radio", { name: "06:30" })).toBeNull();
    rerender(<TimeGrid key="c" label="Час" times={["19:00"]} value="" onChange={() => {}} />);
    expect(screen.getByRole("radio", { name: "19:00" })).toBeDefined();
  });
});
