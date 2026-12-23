/** Permission codes of the orders module (mirrors internal/orders/module.go). */
export const OP = {
  create: "orders.create",
  view: "orders.view",
  viewAll: "orders.view_all",
  prepare: "orders.prepare",
  /** Administrator: private providers and contract numbers. */
  settings: "orders.settings.manage",
} as const;

export const ANY_ORDERS = [OP.create, OP.view, OP.viewAll, OP.prepare];
