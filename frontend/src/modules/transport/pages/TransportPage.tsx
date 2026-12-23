/**
 * Transport: one page, six tabs (URL `?tab=`): orders, the week's time sheet, product requests, the dispatcher's day
 * board, the fleet and the places (mourning houses, morgues, cemeteries).
 * A tab is offered only to people whose permissions allow it; an unknown or forbidden `?tab=` opens the first one.
 */

import { Suspense, lazy } from "react";
import { useSearchParams } from "react-router-dom";
import { ProductsPanel } from "@/modules/transport/components/ProductsPanel";
import { OrdersPanel } from "@/modules/transport/components/OrdersPanel";
import { uk } from "@/modules/transport/i18n";
import { ANY_TRANSPORT, TP } from "@/modules/transport/permissions";
import { useAuth } from "@/platform/auth/AuthContext";
import { PageHeader } from "@/ui/PageHeader";
import { SkeletonRows } from "@/ui/Skeleton";
import { ViewTabs } from "@/ui/ViewTabs";

const t = uk.transport;

// Loaded when their tab is first opened: desks work in the orders and products tabs.
const BoardPanel = lazy(() => import("@/modules/transport/components/BoardPanel").then((m) => ({ default: m.BoardPanel })));
const TimesheetPanel = lazy(() => import("@/modules/transport/components/TimesheetPanel").then((m) => ({ default: m.TimesheetPanel })));
const FleetPanel = lazy(() => import("@/modules/transport/components/FleetPanel").then((m) => ({ default: m.FleetPanel })));
const PlacesPanel = lazy(() => import("@/modules/transport/components/PlacesPanel").then((m) => ({ default: m.PlacesPanel })));

type TabId = "orders" | "timesheet" | "products" | "board" | "fleet" | "places";

const TABS: { id: TabId; permissions: string[] }[] = [
  { id: "orders", permissions: [TP.create, TP.manage, TP.viewAll, TP.override] },
  { id: "timesheet", permissions: ANY_TRANSPORT },
  { id: "products", permissions: [TP.create, TP.manage, TP.viewAll] },
  { id: "board", permissions: [TP.manage, TP.viewAll] },
  { id: "fleet", permissions: [TP.manage] },
  { id: "places", permissions: [TP.manage] },
];

export default function TransportPage() {
  const { can } = useAuth();
  const [params, setParams] = useSearchParams();
  const allowed = TABS.filter((tab) => can(...tab.permissions));
  const asked = params.get("tab");
  const current = allowed.find((tab) => tab.id === asked) ?? allowed[0];

  return (
    <div className="mx-auto max-w-[1440px] space-y-4 sm:space-y-5">
      <PageHeader title={t.title} className="pb-0" />
      {allowed.length > 1 && (
        <ViewTabs
          idPrefix="transport"
          label={t.tabsLabel}
          tabs={allowed.map(({ id }) => ({ id, label: t.tabs[id] }))}
          active={current?.id}
          onChange={(id) => setParams({ tab: id }, { replace: true })}
          className="max-sm:[&>button]:basis-[30%]"
        />
      )}
      {current && (
        <div role="tabpanel" id={`transport-panel-${current.id}`} aria-labelledby={`transport-tab-${current.id}`} tabIndex={-1} className="focus-visible:outline-hidden">
          <Suspense fallback={<SkeletonRows rows={6} />}>
            {current.id === "orders" && <OrdersPanel />}
            {current.id === "products" && <ProductsPanel />}
            {current.id === "board" && <BoardPanel />}
            {current.id === "timesheet" && <TimesheetPanel />}
            {current.id === "fleet" && <FleetPanel />}
            {current.id === "places" && <PlacesPanel />}
          </Suspense>
        </div>
      )}
    </div>
  );
}
