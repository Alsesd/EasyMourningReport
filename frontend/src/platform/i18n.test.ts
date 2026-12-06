import { describe, it, expect, vi } from "vitest";
import { formatMoney, formatCurrency, parseCents, shiftPeriod, formatPeriodReadable } from "./i18n";

describe("Ukrainian formatting utilities", () => {
  it("formats money correctly from cents", () => {
    expect(formatMoney(0)).toBe("0.00");
    expect(formatMoney(2500)).toBe("25.00");
    expect(formatMoney(125)).toBe("1.25");
    expect(formatMoney(10)).toBe("0.10");
  });

  it("formats currency with hryvnia symbol", () => {
    expect(formatCurrency(2500)).toBe("25,00\u00a0₴");
    expect(formatCurrency(372650)).toBe("3\u00a0726,50\u00a0₴");
  });

  it("parses cents from strings and numbers", () => {
    expect(parseCents("25.00")).toBe(2500);
    expect(parseCents("25,50")).toBe(2550);
    expect(parseCents(" 10.5 ")).toBe(1050);
    expect(parseCents(5000)).toBe(5000);
  });

  it("shifts periods forward and backward", () => {
    expect(shiftPeriod("2026-10", 1)).toBe("2026-11");
    expect(shiftPeriod("2026-10", -1)).toBe("2026-09");
    expect(shiftPeriod("2026-12", 1)).toBe("2027-01");
    expect(shiftPeriod("2026-01", -1)).toBe("2025-12");
  });

  it("formats readable period", () => {
    expect(formatPeriodReadable("2026-10")).toBe("Жовтень 2026");
  });
});

describe("formatDayReadable", () => {
  it("shows the calendar day itself, whatever the device's time zone", async () => {
    const before = process.env.TZ;
    // Noon UTC is already the next day at UTC+14: the formatter must not look at the device's zone.
    process.env.TZ = "Pacific/Kiritimati";
    try {
      vi.resetModules();
      const { formatDayReadable, formatDayShort } = await import("./i18n");
      expect(formatDayReadable("2026-11-06")).toBe("пт, 6 листопада 2026 р.");
      expect(formatDayShort("2026-11-06")).toMatch(/^пт, 6 /);
    } finally {
      process.env.TZ = before;
      vi.resetModules();
    }
  });
});

