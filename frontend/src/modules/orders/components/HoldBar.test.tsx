import { describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen } from "@testing-library/react";
import { HoldBar, mmss } from "./HoldBar";

const at = (hhmm: string) => new Date(`2026-12-20T${hhmm}:00`).getTime() / 1000;

describe("HoldBar", () => {
  it("is disabled with a reason until something is chosen", () => {
    render(<HoldBar holdUntil={null} holdable={false} busy={false} onHold={vi.fn()} onRelease={vi.fn()} />);
    expect((screen.getByRole("button", { name: "Забронювати на 20 хв" }) as HTMLButtonElement).disabled).toBe(true);
    expect(screen.getByText("Спершу оберіть місце з часом або авто.")).toBeDefined();
  });

  it("starts a new hold from the current clock after the editor has been idle", () => {
    let now = at("12:00");
    const props = { holdable: true, busy: false, onHold: vi.fn(), onRelease: vi.fn(), now: () => now };
    const { rerender } = render(<HoldBar {...props} holdUntil={null} />);
    now = at("12:10");
    rerender(<HoldBar {...props} holdUntil={at("12:30")} />);
    expect(screen.getByText("залишилось 20:00")).toBeDefined();
  });

  it("shows the end time, the time left, extend and release while held", () => {
    const onHold = vi.fn();
    const onRelease = vi.fn();
    render(<HoldBar holdUntil={at("12:23")} holdable busy={false} onHold={onHold} onRelease={onRelease} now={() => at("12:10")} />);
    expect(screen.getByText("Заброньовано до 12:23")).toBeDefined();
    expect(screen.getByText("залишилось 13:00")).toBeDefined();
    fireEvent.click(screen.getByRole("button", { name: "Продовжити ще на 20 хв" }));
    fireEvent.click(screen.getByRole("button", { name: "Зняти бронь" }));
    expect(onHold).toHaveBeenCalledOnce();
    expect(onRelease).toHaveBeenCalledOnce();
  });

  it("warns aloud in the last two minutes", () => {
    const props = { holdUntil: at("12:23"), holdable: true, busy: false, onHold: vi.fn(), onRelease: vi.fn() };
    const { unmount } = render(<HoldBar {...props} now={() => at("12:20")} />);
    expect(screen.queryByRole("alert")).toBeNull();
    unmount();
    render(<HoldBar {...props} now={() => at("12:21")} />);
    expect(screen.getByRole("alert").textContent).toContain("Бронь ось-ось закінчиться");
  });

  it("says when an expired hold ended and offers the button again", () => {
    render(<HoldBar holdUntil={at("12:23")} holdable busy={false} onHold={vi.fn()} onRelease={vi.fn()} now={() => at("12:30")} />);
    expect(screen.getByText(/Бронь закінчилась о 12:23/)).toBeDefined();
    expect(screen.getByRole("button", { name: "Забронювати на 20 хв" })).toBeDefined();
  });

  it("formats the countdown", () => {
    expect(mmss(65)).toBe("01:05");
    expect(mmss(-3)).toBe("00:00");
  });
});
