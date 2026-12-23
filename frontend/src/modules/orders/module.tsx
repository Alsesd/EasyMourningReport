/**
 * The order desk: client orders with goods and services, 20-minute holds of halls
 * and cars, «Готово», «Коригування», the preparation list and the rituals scheme. Talks only to /api/v1/orders.
 */

import { lazy } from "react";
import { ShoppingBag, Tags } from "lucide-react";
import type { AppModule } from "@/platform/modules";
import { uk } from "./i18n";
import { ANY_ORDERS, OP } from "./permissions";

export const ordersModule: AppModule = {
  id: "orders",
  title: "Замовлення",
  routes: [
    { path: "orders", component: lazy(() => import("./pages/OrdersPage")), permissions: ANY_ORDERS },
    { path: "orders/:id", component: lazy(() => import("./pages/OrderPage")), permissions: ANY_ORDERS },
    // The contract for printing, without the menu.
    { path: "/print/order/:id", component: lazy(() => import("./pages/PrintPage")), permissions: ANY_ORDERS, layout: "standalone" },
  ],
  nav: [{ id: "orders", to: "/admin/orders", label: uk.orders.nav, icon: ShoppingBag, permissions: ANY_ORDERS, order: 25 }],
  admin: [
    { id: "order-settings", label: uk.orders.settings.title, description: uk.orders.settings.description, group: "catalog", icon: Tags, permissions: [OP.settings], order: 30,
      component: lazy(() => import("./settings/OrderSettingsSection")) },
  ],
  clientOrders: { to: "/admin/orders/new", label: uk.orders.newOrder, permissions: [OP.create] },
  // Home by daily work: the desk that places orders opens them, a store worker who only prepares opens the preparation list.
  landing: [
    { path: "/admin/orders", permissions: [OP.create], priority: 15 },
    { path: "/admin/orders?tab=preparation", permissions: [OP.prepare, OP.view], priority: 16 },
    { path: "/admin/orders", permissions: ANY_ORDERS, priority: 25 },
  ],
};
