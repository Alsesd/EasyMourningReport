import { useState } from "react";
import { describe, expect, it } from "vitest";
import { fireEvent, render, screen } from "@testing-library/react";
import { ViewTabs } from "./ViewTabs";

const tabs = [
  { id: "a", label: "Перша" },
  { id: "b", label: "Друга" },
  { id: "c", label: "Третя" },
] as const;

function Harness({ panelId }: { panelId?: string }) {
  const [active, setActive] = useState<"a" | "b" | "c">("a");
  return <ViewTabs tabs={tabs} active={active} onChange={setActive} label="Розділи" idPrefix="x" panelId={panelId} className="extra" />;
}
const selected = () => screen.getByRole("tab", { selected: true });

describe("ViewTabs", () => {
  it("names each tab and its panel, and keeps one tab stop", () => {
    render(<Harness />);
    expect(screen.getByRole("tablist", { name: "Розділи" }).className).toBe("view-tabs extra");
    expect(selected().id).toBe("x-tab-a");
    expect(selected().getAttribute("aria-controls")).toBe("x-panel-a");
    expect(screen.getAllByRole("tab").map((t) => t.tabIndex)).toEqual([0, -1, -1]);
  });

  it("points every tab at a shared panel", () => {
    render(<Harness panelId="one" />);
    expect(screen.getAllByRole("tab").every((t) => t.getAttribute("aria-controls") === "one")).toBe(true);
  });

  it("moves selection and focus with the arrows, Home and End", () => {
    render(<Harness />);
    for (const [key, id] of [["ArrowLeft", "c"], ["ArrowRight", "a"], ["End", "c"], ["Home", "a"], ["ArrowRight", "b"]]) {
      fireEvent.keyDown(selected(), { key });
      expect(selected().id).toBe(`x-tab-${id}`);
      expect(document.activeElement).toBe(selected());
    }
  });
});
