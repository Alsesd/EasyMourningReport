import { afterEach, describe, expect, it, vi } from "vitest";
import { render, screen, fireEvent } from "@testing-library/react";
import { MakerMark } from "./MakerMark";

afterEach(() => vi.restoreAllMocks());

describe("MakerMark", () => {
  it("keeps the credit out of the page until three quick activations", () => {
    const clock = vi.spyOn(performance, "now").mockReturnValue(0);
    render(<MakerMark />);
    const logo = screen.getByRole("button");
    expect(screen.queryByText("Alsesd")).toBeNull();
    fireEvent.click(logo);
    fireEvent.click(logo);
    clock.mockReturnValue(1600);
    fireEvent.click(logo);
    fireEvent.click(logo);
    expect(screen.queryByText("Alsesd")).toBeNull();
    fireEvent.click(logo);
    expect(screen.getByRole("status").textContent).toContain("made by Alsesd");
    fireEvent.click(logo);
    expect(screen.queryByRole("status")).toBeNull();
  });

  it("resets on Escape and focus loss", () => {
    render(<MakerMark />);
    const logo = screen.getByRole("button");
    for (const close of [() => fireEvent.keyDown(logo, { key: "Escape" }), () => fireEvent.blur(logo)]) {
      for (let i = 0; i < 3; i++) fireEvent.click(logo);
      expect(logo.getAttribute("aria-expanded")).toBe("true");
      close();
      expect(screen.queryByText("Alsesd")).toBeNull();
    }
  });
});
