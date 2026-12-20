/** Permission codes of the orders module (mirrors internal/orders/module.go). */
export const OP = {
  create: "orders.create",
  view: "orders.view",
  viewAll: "orders.view_all",
  prepare: "orders.prepare",
} as const;

export const ANY_ORDERS = [OP.create, OP.view, OP.viewAll, OP.prepare];
