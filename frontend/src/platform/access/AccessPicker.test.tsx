import { afterEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import RolesSection from "./RolesSection";
import { accessApi } from "./api";
import { areas, permissions } from "./accessFixtures";
import type { RoleDTO } from "@/platform/api/types";

const role = (codes: string[], over: Partial<RoleDTO> = {}): RoleDTO => ({
  id: 7, key: null, name: "Роль", scope: "platform", organisation_id: null, organisation_name: null,
  permissions: codes, built_in: false, all_permissions: false, user_count: 1, ...over,
});

/** Shows the list with one role, waits for the levels and opens the editor. */
async function edit(r: RoleDTO) {
  vi.spyOn(accessApi, "roles").mockResolvedValue([r]);
  vi.spyOn(accessApi, "permissions").mockResolvedValue(permissions);
  vi.spyOn(accessApi, "accessAreas").mockResolvedValue(areas);
  vi.spyOn(accessApi, "organisations").mockResolvedValue([]);
  const update = vi.spyOn(accessApi, "updateRole").mockResolvedValue(r);
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <RolesSection notify={vi.fn()} />
    </QueryClientProvider>,
  );
  fireEvent.click(await screen.findByRole("button", { name: "Редагувати" }));
  await screen.findByLabelText("Користувачі");
  return update;
}
const select = (label: string) => screen.getByLabelText<HTMLSelectElement>(label);
const chosen = (label: string) => select(label).selectedOptions[0].textContent;
const extra = () => screen.getByRole("button", { name: /^Додатково/ });
async function savedCodes(update: Awaited<ReturnType<typeof edit>>) {
  fireEvent.click(screen.getByRole("button", { name: "Зберегти" }));
  await waitFor(() => expect(update).toHaveBeenCalledTimes(1));
  return update.mock.calls[0][1].permissions;
}

describe("AccessPicker", () => {
  afterEach(() => vi.restoreAllMocks());

  it("keeps covered codes when the role is only renamed", async () => {
    const codes = ["platform.users.manage", "org.users.manage", "orders.view", "orders.create"];
    const update = await edit(role(codes));
    expect(chosen("Користувачі")).toBe("Усі користувачі");
    expect(chosen("Замовлення свого підрозділу")).toBe("Оформлення");
    expect(extra().getAttribute("aria-expanded")).toBe("false");
    fireEvent.change(screen.getByLabelText("Назва ролі"), { target: { value: "Інша" } });
    expect(await savedCodes(update)).toEqual(codes);
    expect(update.mock.calls[0][1].name).toBe("Інша");
  });

  it("replaces only the chosen area's codes", async () => {
    const update = await edit(role(["reports.submit", "orders.view", "transport.orders.override"]));
    fireEvent.change(select("Замовлення свого підрозділу"), { target: { value: "full" } });
    expect(chosen("Звіт свого підрозділу")).toBe("Заповнення");
    expect(chosen("Транспорт усіх підрозділів")).toBe("Немає доступу");
    // «Перегляд» was held and the new level covers it, so it stays
    expect(await savedCodes(update)).toEqual(["reports.submit", "orders.view", "transport.orders.override", "orders.create", "orders.prepare"]);
  });

  it("shows a partial set as special with its permissions, and saves it unchanged", async () => {
    const update = await edit(role(["orders.prepare"]));
    expect(chosen("Замовлення свого підрозділу")).toBe("Особливий набір");
    const describedBy = select("Замовлення свого підрозділу").getAttribute("aria-describedby")!;
    expect(document.getElementById(describedBy)?.textContent).toContain("«Підготовка товарів»");
    expect(screen.getByText("Замовлення свого підрозділу: особливий набір (Підготовка товарів)")).toBeDefined();
    expect(extra().getAttribute("aria-expanded")).toBe("true");
    expect(await savedCodes(update)).toEqual(["orders.prepare"]);
  });

  it("stays open while single permissions are ticked into a level", async () => {
    await edit(role(["orders.prepare"]));
    fireEvent.click(screen.getByLabelText("Перегляд замовлень підрозділу"));
    expect(chosen("Замовлення свого підрозділу")).toBe("Підготовка");
    expect(extra().getAttribute("aria-expanded")).toBe("true");
  });

  it("lists the override apart from the levels as a warned exception", async () => {
    const update = await edit(role(["transport.orders.manage", "transport.orders.override"]));
    expect(chosen("Транспорт усіх підрозділів")).toBe("Обробка");
    expect(screen.getByText("Транспорт усіх підрозділів: Обробка")).toBeDefined();
    expect(extra().getAttribute("aria-expanded")).toBe("true");
    const group = screen.getByRole("group", { name: "Винятки" });
    expect(within(group).getAllByRole("checkbox")).toHaveLength(1);
    expect(screen.getAllByRole("checkbox")).toHaveLength(permissions.length);
    fireEvent.click(within(group).getByLabelText("Ручне коригування"));
    expect(chosen("Транспорт усіх підрозділів")).toBe("Обробка");
    expect(await savedCodes(update)).toEqual(["transport.orders.manage"]);
  });

  it("says that own-division access needs a division", async () => {
    await edit(role(["org.users.manage"]));
    const hint = (label: string) => document.getElementById(select(label).getAttribute("aria-describedby")!)?.textContent ?? "";
    expect(hint("Звіт свого підрозділу")).toContain("Діє лише для користувача з підрозділом");
    expect(hint("Користувачі")).toContain("Діє лише для користувача з підрозділом");
    expect(hint("Транспорт усіх підрозділів")).not.toContain("Діє лише");
    fireEvent.change(select("Користувачі"), { target: { value: "all" } });
    expect(hint("Користувачі")).not.toContain("Діє лише");
  });

  it("keeps the built-in administrator locked", async () => {
    const codes = permissions.filter((p) => p.scope === "platform").map((p) => p.code);
    await edit(role(codes, { key: "platform_admin", built_in: true, all_permissions: true }));
    expect(chosen("Користувачі")).toBe("Усі користувачі");
    expect(chosen("Звіт свого підрозділу")).toBe("Немає доступу");
    for (const area of areas) expect(select(area.label).disabled).toBe(true);
    const boxes = screen.getAllByRole<HTMLInputElement>("checkbox");
    expect(boxes).toHaveLength(codes.length);
    expect(boxes.every((b) => b.disabled && b.checked)).toBe(true);
  });
});
