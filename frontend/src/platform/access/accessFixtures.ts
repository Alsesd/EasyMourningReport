/** Permissions and access areas shaped like the server's, for the role editor's tests. */
import type { AccessAreaDTO, AccessLevelDTO, PermissionDTO } from "@/platform/api/types";

const perm = (code: string, label: string, scope: PermissionDTO["scope"], module: string, module_title: string): PermissionDTO => ({
  code, label, scope, module, module_title, description: "",
});
const level = (key: string, label: string, codes: string[], covers: string[] = []): AccessLevelDTO => ({
  key, label, description: `Опис: ${label}`, codes, covers,
});
const area = (key: string, label: string, module: string, module_title: string, levels: AccessLevelDTO[]): AccessAreaDTO => ({
  key, label, description: `Про: ${label}`, module, module_title, levels,
});

export const permissions: PermissionDTO[] = [
  perm("platform.users.manage", "Керування всіма користувачами", "platform", "platform", "Платформа"),
  perm("org.users.manage", "Користувачі свого підрозділу", "organisation", "platform", "Платформа"),
  perm("reports.submit", "Заповнення звіту", "organisation", "reports", "Звіти"),
  perm("transport.orders.view_all", "Перегляд усього транспорту", "platform", "transport", "Транспорт"),
  perm("transport.orders.manage", "Обробка транспорту", "platform", "transport", "Транспорт"),
  perm("transport.orders.override", "Ручне коригування", "platform", "transport", "Транспорт"),
  perm("orders.create", "Оформлення замовлень", "organisation", "orders", "Замовлення"),
  perm("orders.view", "Перегляд замовлень підрозділу", "organisation", "orders", "Замовлення"),
  perm("orders.prepare", "Підготовка товарів", "organisation", "orders", "Замовлення"),
];

export const areas: AccessAreaDTO[] = [
  area("platform.users", "Користувачі", "platform", "Платформа", [
    level("own", "Свій підрозділ", ["org.users.manage"]),
    level("all", "Усі користувачі", ["platform.users.manage"], ["org.users.manage"]),
  ]),
  area("reports.own", "Звіт свого підрозділу", "reports", "Звіти", [level("submit", "Заповнення", ["reports.submit"])]),
  area("transport.all", "Транспорт усіх підрозділів", "transport", "Транспорт", [
    level("view", "Перегляд", ["transport.orders.view_all"]),
    level("manage", "Обробка", ["transport.orders.manage"], ["transport.orders.view_all"]),
  ]),
  area("orders.own", "Замовлення свого підрозділу", "orders", "Замовлення", [
    level("view", "Перегляд", ["orders.view"]),
    level("prepare", "Підготовка", ["orders.view", "orders.prepare"]),
    level("create", "Оформлення", ["orders.create"], ["orders.view"]),
    level("full", "Оформлення й підготовка", ["orders.create", "orders.prepare"], ["orders.view"]),
  ]),
];
