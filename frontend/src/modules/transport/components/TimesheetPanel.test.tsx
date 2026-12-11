import { describe, it, expect, beforeEach, afterEach, vi } from "vitest";
import { render, screen, fireEvent, waitFor, within } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { TimesheetPanel } from "./TimesheetPanel";
import { transportApi } from "@/modules/transport/api";
import { formatDayReadable, todayIso } from "@/modules/transport/i18n";
import { rangeDays, weekStart } from "@/modules/transport/timesheet";
import type { Schedule, ScheduleBooking, ScheduleResource } from "@/modules/transport/types";
import { AuthProvider } from "@/platform/auth/AuthContext";
import type { SessionDTO } from "@/platform/api/types";

const session: SessionDTO = {
  user_id: 2, login: "boss", full_name: "Диспетчер", organisation: null,
  roles: ["Диспетчер"], permissions: ["transport.orders.manage"], modules: ["transport"], period: "2026-12",
};

const today = todayIso();
const days = rangeDays(weekStart(today));
const other = days.find((d) => d !== today)!;

const res = (key: string, kind: ScheduleResource["kind"], label: string, active = true): ScheduleResource => ({ key, kind, id: null, label, note: "", active });
const booking = (over: Partial<ScheduleBooking>): ScheduleBooking => ({
  resource: "car:1", start: `${today}T09:00`, end: `${today}T13:00`, part: "route", source: "order", id: 1, status: "accepted",
  military: false, mine: true, organisation: "Філія А", title: "Іваненко І. І.", holds: true, ...over,
});
const schedule = (resources: ScheduleResource[], bookings: ScheduleBooking[]): Schedule => ({
  from: days[0], to: days[6], trip_minutes: 120, ritual_minutes: 60, resources, bookings,
});

const car = res("car:1", "car", "АА 1111 АА");
const car2 = res("car:2", "car", "КК 7777 КК");
const hall = res("place:4", "mourning_house", "Зал «Світлиця»");

function renderPanel() {
  vi.stubGlobal("fetch", vi.fn(() => Promise.resolve({ ok: true, status: 200, json: () => Promise.resolve(session) })));
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={client}>
      <AuthProvider>
        <MemoryRouter>
          <TimesheetPanel />
        </MemoryRouter>
      </AuthProvider>
    </QueryClientProvider>,
  );
}

/** The wide-grid cell button of a resource-day. */
function gridCell(resource: string, day: string): HTMLButtonElement {
  const cell = within(screen.getByRole("table")).getAllByRole("button").find((b) => b.dataset.cell === `${resource}|${day}`);
  if (!cell) throw new Error(`no cell ${resource}|${day}`);
  return cell as HTMLButtonElement;
}

/** The phone-list row button of a resource (the rows show one day). */
function phoneRow(resource: string): HTMLButtonElement {
  const table = screen.getByRole("table");
  const row = Array.from(document.querySelectorAll<HTMLButtonElement>("button[data-cell]")).find((b) => !table.contains(b) && b.dataset.cell?.startsWith(`${resource}|`));
  if (!row) throw new Error(`no row ${resource}`);
  return row;
}

describe("TimesheetPanel", () => {
  beforeEach(() => {
    vi.restoreAllMocks();
  });
  afterEach(() => vi.unstubAllGlobals());

  it("says a cell is free by its own bookings only, whatever the filter or other cars", async () => {
    vi.spyOn(transportApi, "schedule").mockResolvedValue(schedule([car, hall], [booking({ start: `${today}T21:30`, end: `${today}T23:30` })]));
    renderPanel();
    await screen.findByRole("table");
    const label = () => gridCell("place:4", today).getAttribute("aria-label") ?? "";
    expect(label()).toContain("06:00–22:00");
    expect(label()).not.toContain("24:00");
    // The late car widens only its own cell.
    expect(gridCell("car:1", today).getAttribute("aria-label")).toContain("06:00–21:30, 23:30–24:00");
    const before = label();
    fireEvent.click(screen.getByRole("button", { name: "Зали й морги" }));
    expect(label()).toBe(before);
  });

  it("moves focus to the day detail and back to the cell when it closes", async () => {
    vi.spyOn(transportApi, "schedule").mockResolvedValue(schedule([car, hall], []));
    renderPanel();
    await screen.findByRole("table");
    const cell = gridCell("place:4", today);
    cell.focus();
    fireEvent.click(cell);
    await waitFor(() => expect(document.activeElement?.id).toBe("timesheet-day-title"));
    fireEvent.click(screen.getByRole("button", { name: "Закрити" }));
    expect(screen.queryByText("Цього дня записів немає.")).toBeNull();
    expect(document.activeElement).toBe(gridCell("place:4", today));
  });

  it("keeps the close button out of the heading", async () => {
    vi.spyOn(transportApi, "schedule").mockResolvedValue(schedule([hall], []));
    renderPanel();
    await screen.findByRole("table");
    fireEvent.click(gridCell("place:4", today));
    const heading = await screen.findByRole("heading", { level: 2, name: new RegExp(formatDayReadable(today)) });
    expect(within(heading).queryByRole("button")).toBeNull();
    expect(screen.getByRole("button", { name: "Закрити" })).toBeTruthy();
  });

  it("on phones the open detail follows the chosen day, and the filter hides a hidden car's detail", async () => {
    vi.spyOn(transportApi, "schedule").mockResolvedValue(schedule([car, hall], []));
    renderPanel();
    await screen.findByRole("table");
    fireEvent.click(phoneRow("car:1"));
    const title = () => document.getElementById("timesheet-day-title")?.textContent ?? "";
    await waitFor(() => expect(title()).toContain(formatDayReadable(today)));
    const chips = within(screen.getByRole("group", { name: "Дні тижня" })).getAllByRole("button");
    fireEvent.click(chips[days.indexOf(other)]);
    expect(title()).toContain(formatDayReadable(other));
    expect(phoneRow("car:1").getAttribute("aria-pressed")).toBe("true");
    fireEvent.click(screen.getByRole("button", { name: "Зали й морги" }));
    expect(document.getElementById("timesheet-day")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Усе" }));
    expect(document.getElementById("timesheet-day")).not.toBeNull();
  });

  it("shows a failed load as an error with a retry, not as an empty fleet", async () => {
    const spy = vi.spyOn(transportApi, "schedule").mockRejectedValue(new Error("boom"));
    renderPanel();
    expect(await screen.findByText("Не вдалося завантажити дані.")).toBeTruthy();
    expect(screen.queryByText(/Додайте їх в «Автопарк»/)).toBeNull();
    spy.mockResolvedValue(schedule([car], []));
    fireEvent.click(screen.getByRole("button", { name: "Спробувати знову" }));
    await screen.findByRole("table");
    expect(spy).toHaveBeenCalledTimes(2);
  });

  it("names a free-text plate as not in the fleet, not out of work", async () => {
    const plate = res("plate:АХ0000АА", "car", "АХ 0000 АА", false);
    const off = res("car:9", "car", "ВВ 9999 ВВ", false);
    vi.spyOn(transportApi, "schedule").mockResolvedValue(schedule([plate, off], [booking({ resource: plate.key })]));
    renderPanel();
    const table = await screen.findByRole("table");
    const plateRow = within(table).getByText("АХ 0000 АА").closest("tr")!;
    expect(within(plateRow).getByText("немає в автопарку")).toBeTruthy();
    expect(within(plateRow).queryByText("не працює")).toBeNull();
    expect(plateRow.className).not.toContain("opacity-70");
    const offRow = within(table).getByText("ВВ 9999 ВВ").closest("tr")!;
    expect(within(offRow).getByText("не працює")).toBeTruthy();
  });

  it("draws done bookings with an outline, never faded", async () => {
    vi.spyOn(transportApi, "schedule").mockResolvedValue(schedule([car], [booking({ holds: false, status: "done" })]));
    const { container } = renderPanel();
    await screen.findByRole("table");
    expect(container.querySelector("[class*='opacity-40']")).toBeNull();
    expect(container.querySelectorAll(".border-primary.bg-primary\\/20").length).toBeGreaterThan(0);
  });

  it("is one tab stop with arrow keys between the cells", async () => {
    vi.spyOn(transportApi, "schedule").mockResolvedValue(schedule([car, car2, hall], []));
    renderPanel();
    const table = await screen.findByRole("table");
    const stops = () => within(table).getAllByRole("button").filter((b) => b.tabIndex === 0);
    expect(stops()).toHaveLength(1);
    expect(stops()[0].dataset.cell).toBe(`car:1|${today}`);
    const di = days.indexOf(today);
    const first = gridCell("car:1", days[0]);
    first.focus();
    fireEvent.keyDown(first, { key: "ArrowRight" });
    expect(document.activeElement).toBe(gridCell("car:1", days[1]));
    expect(first.tabIndex).toBe(-1);
    expect(stops()).toHaveLength(1);
    fireEvent.keyDown(document.activeElement!, { key: "ArrowDown" });
    expect(document.activeElement).toBe(gridCell("car:2", days[1]));
    // Across the cars / halls group header.
    fireEvent.keyDown(document.activeElement!, { key: "ArrowDown" });
    expect(document.activeElement).toBe(gridCell("place:4", days[1]));
    fireEvent.keyDown(document.activeElement!, { key: "ArrowDown" });
    expect(document.activeElement).toBe(gridCell("place:4", days[1]));
    fireEvent.keyDown(document.activeElement!, { key: "End" });
    expect(document.activeElement).toBe(gridCell("place:4", days[6]));
    fireEvent.keyDown(document.activeElement!, { key: "ArrowRight" });
    expect(document.activeElement).toBe(gridCell("place:4", days[6]));
    fireEvent.keyDown(document.activeElement!, { key: "Home" });
    expect(document.activeElement).toBe(gridCell("place:4", days[0]));
    expect(di).toBeGreaterThanOrEqual(0);
  });
});
