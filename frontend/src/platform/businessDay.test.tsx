import { act, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { BusinessDayProvider, useToday } from "./businessDay";
import { todayIso } from "./i18n";

function DateLabel() {
  return <output>{useToday()}</output>;
}

describe("business calendar", () => {
  afterEach(() => vi.useRealTimers());

  it("starts in the business zone and advances across midnight without a reload", () => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date("2026-11-30T21:59:30Z"));
    render(<BusinessDayProvider timeZone="Europe/Kyiv"><DateLabel /></BusinessDayProvider>);
    expect(screen.getByRole("status").textContent).toBe("2026-11-30");
    act(() => vi.advanceTimersByTime(60_000));
    expect(screen.getByRole("status").textContent).toBe("2026-12-01");
  });

  it("uses the device calendar for a zone the browser cannot resolve", () => {
    render(<BusinessDayProvider timeZone="Unknown/City"><DateLabel /></BusinessDayProvider>);
    expect(screen.getByRole("status").textContent).toBe(todayIso());
  });
});
