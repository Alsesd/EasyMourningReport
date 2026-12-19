/**
 * «Замовлення» (dev): three tabs (URL `?tab=`): «Обряди» (the rituals scheme, the default), «Замовлення» (drafts and
 * placed orders) — «Нове замовлення» is in the page header, on every tab — and «Підготовка» (goods to prepare). A tab is offered only to those allowed.
 */

import { useEffect, useRef, useState } from "react";
import { Link, useLocation, useSearchParams } from "react-router-dom";
import { Plus } from "lucide-react";
import { useAuth } from "@/platform/auth/AuthContext";
import { buttonClass } from "@/ui/Button";
import { Notice, type NoticeMessage } from "@/ui/Notice";
import { PageHeader } from "@/ui/PageHeader";
import { cn } from "@/ui/utils";
import { OrdersPanel } from "../components/OrdersPanel";
import { PreparationPanel } from "../components/PreparationPanel";
import { RitualsPanel } from "../components/RitualsPanel";
import { uk } from "../i18n";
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
  const refs = useRef<Record<string, HTMLButtonElement | null>>({});
  const [notice, setNotice] = useState<NoticeMessage | null>(null);

  useEffect(() => {
    const text = (location.state as { notice?: string } | null)?.notice;
    if (text) setNotice({ kind: "ok", text });
  }, [location.state]);

  const open = (id: TabId) => setParams({ tab: id }, { replace: true });
  const onKey = (e: React.KeyboardEvent, index: number) => {
    const step = e.key === "ArrowRight" ? 1 : e.key === "ArrowLeft" ? -1 : 0;
    const edge = e.key === "Home" ? 0 : e.key === "End" ? allowed.length - 1 : null;
    const next = edge ?? (step ? (index + step + allowed.length) % allowed.length : null);
    if (next === null) return;
    e.preventDefault();
    open(allowed[next].id);
    refs.current[allowed[next].id]?.focus();
  };

  return (
    <div className="mx-auto max-w-[1180px] space-y-6">
      <PageHeader
        title={t.title}
        actions={
          can(OP.create) && (
            <Link to="/admin/orders/new" className={buttonClass("primary")}>
              <Plus className="h-4 w-4" aria-hidden="true" />
              {t.newOrder}
            </Link>
          )
        }
      />
      <Notice message={notice} onDismiss={() => setNotice(null)} dismissLabel={uk.common.close} />
      <div role="tablist" aria-label={t.tabsLabel} className="-mx-4 flex gap-1 overflow-x-auto border-b border-border px-4 sm:mx-0 sm:px-0">
        {allowed.map((tab, i) => {
          const selected = tab.id === current?.id;
          return (
            <button
              key={tab.id}
              ref={(el) => {
                refs.current[tab.id] = el;
              }}
              type="button"
              role="tab"
              id={`orders-tab-${tab.id}`}
              aria-selected={selected}
              aria-controls={`orders-panel-${tab.id}`}
              tabIndex={selected ? 0 : -1}
              onClick={() => open(tab.id)}
              onKeyDown={(e) => onKey(e, i)}
              className={cn(
                "-mb-px min-h-[44px] shrink-0 border-b-2 px-3 text-sm font-medium transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary sm:px-4",
                selected ? "border-primary text-text-main" : "border-transparent text-text-muted hover:text-text-main",
              )}
            >
              {t.tabs[tab.id]}
            </button>
          );
        })}
      </div>
      {current && (
        <div role="tabpanel" id={`orders-panel-${current.id}`} aria-labelledby={`orders-tab-${current.id}`} tabIndex={-1} className="focus-visible:outline-none">
          {current.id === "rituals" && <RitualsPanel />}
          {current.id === "orders" && <OrdersPanel />}
          {current.id === "preparation" && <PreparationPanel />}
        </div>
      )}
    </div>
  );
}
