/**
 * The order desk (dev build only, see platform/dev): client orders with goods and services, 20-minute holds of halls
 * and cars, «Готово», «Коригування», the preparation list and the rituals scheme. Talks only to /api/v1/orders.
 */

import { lazy } from "react";
import { ClipboardList } from "lucide-react";
import type { AppModule } from "@/platform/modules";
import { uk } from "./i18n";
import { ANY_ORDERS } from "./permissions";

export const ordersModule: AppModule = {
  id: "orders",
  title: "Замовлення (dev)",
  routes: [
    { path: "orders", component: lazy(() => import("./pages/OrdersPage")), permissions: ANY_ORDERS },
    { path: "orders/:id", component: lazy(() => import("./pages/OrderPage")), permissions: ANY_ORDERS },
    // The contract for printing, without the menu.
    { path: "/print/order/:id", component: lazy(() => import("./pages/PrintPage")), permissions: ANY_ORDERS, layout: "standalone" },
  ],
  nav: [{ id: "orders", to: "/admin/orders", label: uk.orders.nav, icon: ClipboardList, permissions: ANY_ORDERS, order: 25 }],
  landing: [{ path: "/admin/orders", permissions: ANY_ORDERS, priority: 25 }],
};
