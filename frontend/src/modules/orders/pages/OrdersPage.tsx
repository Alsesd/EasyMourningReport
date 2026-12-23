/**
 * «Замовлення»: three tabs (URL `?tab=`): «Обряди» (the rituals scheme, the default), «Замовлення» (drafts and
 * placed orders) — «Нове замовлення» is in the page header, on every tab — and «Підготовка» (goods to prepare). A tab is offered only to those allowed.
 */

import { useEffect, useState } from "react";
import { Link, useLocation, useSearchParams } from "react-router-dom";
import { CalendarPlus, Plus } from "lucide-react";
import { useQueryClient } from "@tanstack/react-query";
import { useAuth } from "@/platform/auth/AuthContext";
import { useToday } from "@/platform/businessDay";
import { Button, buttonClass } from "@/ui/Button";
import { Notice, type NoticeMessage } from "@/ui/Notice";
import { PageHeader } from "@/ui/PageHeader";
import { ViewTabs } from "@/ui/ViewTabs";
import { cn } from "@/ui/utils";
import { OrdersPanel } from "../components/OrdersPanel";
import { PreparationPanel } from "../components/PreparationPanel";
import { QuickBooking, type SlotDraft } from "../components/QuickBooking";
import { RitualsPanel } from "../components/RitualsPanel";
import { whoOf } from "../draft";
import { formatDayShort, uk } from "../i18n";
import { ANY_ORDERS, OP } from "../permissions";

const t = uk.orders;

type TabId = "rituals" | "orders" | "preparation";

const TABS: { id: TabId; permissions: string[] }[] = [
  { id: "rituals", permissions: [OP.create, OP.view, OP.viewAll] },
  { id: "orders", permissions: ANY_ORDERS },
  { id: "preparation", permissions: ANY_ORDERS },
];

export default function OrdersPage() {
  const { can } = useAuth();
  const [params, setParams] = useSearchParams();
  const location = useLocation();
  const allowed = TABS.filter((tab) => can(...tab.permissions));
  const current = allowed.find((tab) => tab.id === params.get("tab")) ?? allowed[0];
  const qc = useQueryClient();
  const today = useToday();
  const desk = can(OP.create);
  const [day, setDay] = useState(today);
  const [slot, setSlot] = useState<SlotDraft | null>(null);
  const [booked, setBooked] = useState(0);
  const [notice, setNotice] = useState<NoticeMessage | null>(null);

  useEffect(() => {
    const text = (location.state as { notice?: string } | null)?.notice;
    if (text) setNotice({ kind: "ok", text });
  }, [location.state]);

  return (
    <div className="mx-auto max-w-[1180px] space-y-4 sm:space-y-5">
      <PageHeader
        className="pb-0"
        title={t.title}
        actions={
          can(OP.create) && (
            <div className="grid grid-cols-2 gap-2 max-sm:w-full sm:flex">
              <Button type="button" variant="secondary" className="max-sm:px-2" onClick={() => setSlot({ day: current?.id === "rituals" ? day : today })}>
                <CalendarPlus className="h-4 w-4" aria-hidden="true" />
                {t.bookSlot}
              </Button>
              <Link to="/admin/orders/new" className={cn(buttonClass("primary"), "max-sm:px-2")}>
                <Plus className="h-4 w-4" aria-hidden="true" />
                {t.newOrder}
              </Link>
            </div>
          )
        }
      />
      <QuickBooking
        slot={slot}
        onClose={() => setSlot(null)}
        onBooked={(o) => {
          setSlot(null);
          setBooked(o.id);
          setDay(o.service_date);
          qc.setQueryData(["orders", "order", o.id], o);
          setNotice({ kind: "ok", text: t.booked([formatDayShort(o.service_date), o.booking.ritual?.start, o.reservation?.name, whoOf(o)].filter(Boolean).join(", ")) });
        }}
      />
      <Notice message={notice} onDismiss={() => setNotice(null)} dismissLabel={uk.common.close} />
      {booked > 0 && notice?.kind === "ok" && (
        <Link to={`/admin/orders/${booked}`} className={buttonClass("outline")}>
          {t.openBooking}
        </Link>
      )}
      <ViewTabs
        idPrefix="orders"
        label={t.tabsLabel}
        tabs={allowed.map(({ id }) => ({ id, label: t.tabs[id] }))}
        active={current?.id}
        onChange={(id) => setParams({ tab: id }, { replace: true })}
      />
      {current && (
        <div role="tabpanel" id={`orders-panel-${current.id}`} aria-labelledby={`orders-tab-${current.id}`} tabIndex={-1} className="focus-visible:outline-hidden">
          {current.id === "rituals" && <RitualsPanel day={day} onDay={setDay} onBook={desk ? setSlot : undefined} />}
          {current.id === "orders" && <OrdersPanel />}
          {current.id === "preparation" && <PreparationPanel />}
        </div>
      )}
    </div>
  );
}
