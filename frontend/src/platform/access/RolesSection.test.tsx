import { describe, it, expect, afterEach, vi } from "vitest";
import { render, screen, fireEvent, waitFor, within } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import RolesSection from "./RolesSection";
import { accessApi } from "./api";
import type { RoleDTO } from "@/platform/api/types";
import { ModuleRegistryContext, type AppModule } from "@/platform/modules";
import { FileText, Truck } from "lucide-react";

const modules: AppModule[] = [
  { id: "reports", title: "Звіти", routes: [], nav: [{ id: "reports", to: "/admin/reports", label: "Звіти", icon: FileText, permissions: ["reports.review"], order: 10 }] },
  { id: "transport", title: "Транспорт", routes: [], nav: [{ id: "transport", to: "/admin/transport", label: "Транспорт", icon: Truck, permissions: ["transport.orders.manage"], order: 20 }] },
];

const perms = [
  { code: "reports.submit", label: "Заповнення звіту", scope: "organisation", module: "reports", description: "d" },
  { code: "platform.audit.view", label: "Журнал дій", scope: "platform", module: "platform", description: "d" },
];
const role = (id: number, name: string, over: Partial<RoleDTO> = {}): RoleDTO =>
  ({ id, key: null, name, scope: "organisation", organisation_id: null, organisation_name: null, permissions: ["reports.submit"], built_in: false, all_permissions: false, user_count: 1, ...over }) as RoleDTO;

function show() {
  const notify = vi.fn();
  vi.spyOn(accessApi, "permissions").mockResolvedValue(perms as never);
  vi.spyOn(accessApi, "organisations").mockResolvedValue([]);
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <ModuleRegistryContext.Provider value={modules}>
        <RolesSection notify={notify} />
      </ModuleRegistryContext.Provider>
    </QueryClientProvider>,
  );
  return notify;
}

describe("RolesSection", () => {
  afterEach(() => vi.restoreAllMocks());

  it("lists roles with their scope and creates a new one", async () => {
    vi.spyOn(accessApi, "roles").mockResolvedValue([role(1, "Адміністратор", { key: "platform_admin", scope: "platform", built_in: true, all_permissions: true }), role(2, "Диспетчер")]);
    const create = vi.spyOn(accessApi, "createRole").mockResolvedValue(role(3, "Нова"));
    const notify = show();
    expect(await screen.findByText("Диспетчер")).toBeDefined();
    expect(screen.getByText("Вбудована")).toBeDefined();
    fireEvent.click(screen.getByRole("button", { name: /Створити роль/ }));
    fireEvent.change(await screen.findByLabelText("Назва ролі"), { target: { value: "Нова" } });
    fireEvent.click(screen.getByLabelText(/Заповнення звіту/));
    fireEvent.click(screen.getAllByRole("button", { name: "Створити роль" }).at(-1)!);
    await waitFor(() => expect(create).toHaveBeenCalledTimes(1));
    expect(create.mock.calls[0][0]).toMatchObject({ name: "Нова", permissions: expect.any(Array) });
    await waitFor(() => expect(notify).toHaveBeenCalledWith("Зміни збережено."));
  });

  it("deletes a role after a confirmation and shows server errors", async () => {
    vi.spyOn(accessApi, "roles").mockResolvedValue([role(2, "Диспетчер")]);
    const del = vi.spyOn(accessApi, "deleteRole").mockRejectedValueOnce(new Error("Роль використовується")).mockResolvedValue({ message: "ok" } as never);
    const notify = show();
    fireEvent.click(await screen.findByRole("button", { name: "Видалити роль Диспетчер" }));
    fireEvent.click(within(await screen.findByRole("dialog")).getByRole("button", { name: "Видалити" }));
    await waitFor(() => expect(notify).toHaveBeenCalledWith("Роль використовується", "err"));
    expect(del).toHaveBeenCalledWith(2);
  });

  it("sets a start page from this build's menu, shows it and keeps it on a built-in role", async () => {
    vi.spyOn(accessApi, "roles").mockResolvedValue([
      role(1, "Адміністратор", { key: "platform_admin", scope: "platform", built_in: true, all_permissions: true, home_page: "/admin/transport" }),
      role(2, "Диспетчер"),
    ]);
    const update = vi.spyOn(accessApi, "updateRole").mockResolvedValue(role(2, "Диспетчер"));
    show();
    expect(await screen.findByText("Стартова сторінка: Транспорт")).toBeDefined();
    const row = (await screen.findByText("Диспетчер")).closest("[data-role-id]") as HTMLElement;
    fireEvent.click(within(row).getByRole("button", { name: /Редагувати/ }));
    const select = (await within(row).findByLabelText("Стартова сторінка")) as HTMLSelectElement;
    expect([...select.options].map((o) => o.textContent)).toEqual(["Автоматично", "Звіти", "Транспорт"]);
    fireEvent.change(select, { target: { value: "/admin/reports" } });
    fireEvent.click(within(row).getByRole("button", { name: "Зберегти" }));
    await waitFor(() => expect(update).toHaveBeenCalledTimes(1));
    expect(update.mock.calls[0]).toEqual([2, expect.objectContaining({ home_page: "/admin/reports" })]);

    // The built-in role takes a start page; its permissions stay locked.
    const admin = (await screen.findByText("Адміністратор")).closest("[data-role-id]") as HTMLElement;
    fireEvent.click(within(admin).getByRole("button", { name: /Редагувати/ }));
    expect(((await within(admin).findByLabelText("Стартова сторінка")) as HTMLSelectElement).value).toBe("/admin/transport");
  });

  it("sends the automatic choice as an empty start page", async () => {
    vi.spyOn(accessApi, "roles").mockResolvedValue([role(2, "Диспетчер", { home_page: "/admin/reports" })]);
    const update = vi.spyOn(accessApi, "updateRole").mockResolvedValue(role(2, "Диспетчер"));
    show();
    const row = (await screen.findByText("Диспетчер")).closest("[data-role-id]") as HTMLElement;
    fireEvent.click(within(row).getByRole("button", { name: /Редагувати/ }));
    fireEvent.change(await within(row).findByLabelText("Стартова сторінка"), { target: { value: "" } });
    fireEvent.click(within(row).getByRole("button", { name: "Зберегти" }));
    await waitFor(() => expect(update).toHaveBeenCalledTimes(1));
    expect(update.mock.calls[0][1]).toMatchObject({ home_page: "" });
  });
});
