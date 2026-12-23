/** Permission codes of the transport module (mirrors internal/transport/module.go). */
export const TP = {
  create: "transport.orders.create",
  viewAll: "transport.orders.view_all",
  manage: "transport.orders.manage",
  /** Organisation: read-only «Графік», no right to order. */
  scheduleView: "transport.schedule.view",
  /** Platform: change any order in any status without busy, order-of-time or status checks (logged). */
  override: "transport.orders.override",
} as const;

export const ANY_TRANSPORT = [TP.create, TP.viewAll, TP.manage, TP.override, TP.scheduleView];

/** People who see every organisation's orders (staff). */
export const SEES_ALL = [TP.viewAll, TP.manage, TP.override];
