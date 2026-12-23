import { describe, it, expect, afterEach, vi } from "vitest";
import { act, fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { BrandLogo, CREDIT_MS, LONG_PRESS_MS, TILE_IDLE_MS } from "./BrandLogo";

function renderLogo(to: string | null = "/admin/reports") {
  return render(
    <MemoryRouter initialEntries={["/admin/other"]}>
      <div data-testid="outside">elsewhere</div>
      <BrandLogo to={to ?? undefined} logo={<img alt="" data-testid="logo" />}>
        <span>Легкий звіт</span>
      </BrandLogo>
      <Routes>
        <Route path="/admin/reports" element={<p>start page</p>} />
        <Route path="/admin/other" element={<p>other page</p>} />
      </Routes>
    </MemoryRouter>,
  );
}

const home = () => screen.getByTestId("brand-home");
const press = (opts: Partial<PointerEventInit> = {}) =>
  fireEvent.pointerDown(home(), { pointerId: 1, isPrimary: true, button: 0, clientX: 10, clientY: 10, ...opts });
const longPress = () => {
  press();
  act(() => void vi.advanceTimersByTime(LONG_PRESS_MS));
};
const tap = () => fireEvent.click(screen.getByTestId("maker-tile"));

describe("BrandLogo", () => {
  afterEach(() => vi.useRealTimers());

  it("is a link to the start page: a plain click goes there and reveals nothing", () => {
    renderLogo();
    expect(home().getAttribute("href")).toBe("/admin/reports");
    fireEvent.click(home());
    expect(screen.getByText("start page")).toBeDefined();
    expect(screen.queryByTestId("maker-tile")).toBeNull();
  });

  it("turns over into the A. tile on a long press, goes nowhere, and three taps unfold the credit for three seconds", () => {
    vi.useFakeTimers();
    renderLogo();
    longPress();
    expect(screen.getByTestId("maker-tile").textContent).toContain("A.");
    expect(home().tagName).not.toBe("A");
    fireEvent.pointerUp(home());
    expect(screen.getByText("other page")).toBeDefined();
    tap();
    tap();
    expect(screen.getByTestId("maker-tile").getAttribute("aria-expanded")).toBe("false");
    tap();
    const tile = screen.getByTestId("maker-tile");
    expect(tile.getAttribute("aria-expanded")).toBe("true");
    expect(tile.getAttribute("aria-label")).toContain("made by Alsesd");
    act(() => void vi.advanceTimersByTime(CREDIT_MS));
    expect(screen.queryByTestId("maker-tile")).toBeNull();
    expect(home().getAttribute("href")).toBe("/admin/reports");
  });

  it("turns back on its own when the tile is left alone, on Escape and on a press elsewhere", () => {
    vi.useFakeTimers();
    renderLogo();
    longPress();
    act(() => void vi.advanceTimersByTime(TILE_IDLE_MS - 1));
    expect(screen.getByTestId("maker-tile")).toBeDefined();
    act(() => void vi.advanceTimersByTime(1));
    expect(screen.queryByTestId("maker-tile")).toBeNull();

    longPress();
    fireEvent.keyDown(document, { key: "Escape" });
    expect(screen.queryByTestId("maker-tile")).toBeNull();

    longPress();
    fireEvent.pointerDown(screen.getByTestId("outside"));
    expect(screen.queryByTestId("maker-tile")).toBeNull();
  });

  it("needs three quick taps: slow taps start the count again", () => {
    vi.useFakeTimers();
    renderLogo();
    longPress();
    tap();
    act(() => void vi.advanceTimersByTime(1000));
    tap();
    tap();
    expect(screen.getByTestId("maker-tile").getAttribute("aria-expanded")).toBe("false");
    tap();
    expect(screen.getByTestId("maker-tile").getAttribute("aria-expanded")).toBe("true");
  });

  it("reveals nothing for a scroll, a cancelled gesture, a second finger, a right click or a short press", () => {
    vi.useFakeTimers();
    renderLogo();
    const wait = () => act(() => void vi.advanceTimersByTime(LONG_PRESS_MS * 2));

    press();
    fireEvent.pointerMove(home(), { pointerId: 1, clientX: 10, clientY: 40 });
    wait();
    expect(screen.queryByTestId("maker-tile")).toBeNull();

    press();
    fireEvent.pointerCancel(home(), { pointerId: 1 });
    wait();
    expect(screen.queryByTestId("maker-tile")).toBeNull();

    press();
    fireEvent.pointerDown(home(), { pointerId: 2, isPrimary: false, button: 0 });
    wait();
    expect(screen.queryByTestId("maker-tile")).toBeNull();

    press({ button: 2 });
    wait();
    expect(screen.queryByTestId("maker-tile")).toBeNull();

    press();
    act(() => void vi.advanceTimersByTime(LONG_PRESS_MS - 100));
    fireEvent.pointerUp(home(), { pointerId: 1 });
    wait();
    expect(screen.queryByTestId("maker-tile")).toBeNull();
  });

  it("keeps the phone's own menu shut during a long press", () => {
    vi.useFakeTimers();
    renderLogo();
    press();
    const event = new MouseEvent("contextmenu", { bubbles: true, cancelable: true });
    home().dispatchEvent(event);
    expect(event.defaultPrevented).toBe(true);
  });

  it("leads nowhere without a start page (the sign-in page) but hides the same credit", () => {
    vi.useFakeTimers();
    renderLogo(null);
    expect(home().tagName).toBe("DIV");
    longPress();
    tap();
    tap();
    tap();
    expect(screen.getByTestId("maker-tile").getAttribute("aria-expanded")).toBe("true");
  });
});
