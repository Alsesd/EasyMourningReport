import { describe, expect, it } from "vitest";
import { render, screen } from "@testing-library/react";
import { Combobox } from "./Combobox";
import { DayPicker } from "./DayPicker";
import { PeriodPicker } from "./PeriodPicker";
import { AnchoredPanel } from "./Popover";
import { Select } from "./Select";

/** «Вигляд» at 80% shrinks every rem size (h-11 becomes 35px), so a 44px touch target needs a floor in px. */
describe("touch targets keep 44px at every interface scale", () => {
  it("selects", () => {
    render(
      <>
        <Select aria-label="Поле" className="w-auto text-sm" />
        <DayPicker compact value="2026-12-20" onChange={() => undefined} labels={{ previous: "−", next: "+", day: "День" }} />
        <PeriodPicker value="2026-12" onChange={() => undefined} labels={{ previous: "−", next: "+", month: "Місяць" }} />
      </>,
    );
    for (const name of ["Поле", "Місяць"]) expect(screen.getByRole("combobox", { name }).className).toContain("min-h-touch");
    expect(screen.getByRole("button", { name: /^День: / }).className).toContain("min-h-touch");
  });

  it("icon buttons of the combobox and the anchored panel", () => {
    window.matchMedia = ((query: string) => ({ matches: true, media: query, addEventListener: () => undefined, removeEventListener: () => undefined })) as unknown as typeof window.matchMedia;
    render(
      <>
        <Combobox label="Авто" items={["АА"]} value="АА" onChange={() => undefined} getKey={(x) => x} getLabel={(x) => x} clearable />
        <AnchoredPanel open onOpenChange={() => undefined} trigger={<button type="button">Дзвінок</button>} title="Сповіщення">
          …
        </AnchoredPanel>
      </>,
    );
    for (const name of ["Очистити", "Показати варіанти", "Закрити"]) {
      const cls = screen.getByRole("button", { name, hidden: true }).className;
      expect(cls).toContain("min-h-touch");
      expect(cls).toContain("min-w-touch");
    }
  });
});
