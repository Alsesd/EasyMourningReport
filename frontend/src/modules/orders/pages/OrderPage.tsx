/**
 * One order (`/admin/orders/:id`; `new` starts an empty form that is created on the first change). A draft of the
 * user's own desk opens in the editor; a placed or cancelled order opens as its card.
 */

import { useRef, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Link, useNavigate, useParams } from "react-router-dom";
import { ChevronLeft } from "lucide-react";
import { useAuth } from "@/platform/auth/AuthContext";
import { PageHeader } from "@/ui/PageHeader";
import { QueryError } from "@/ui/QueryError";
import { SkeletonRows } from "@/ui/Skeleton";
import { ordersApi } from "../api";
import { DraftEditor } from "../components/DraftEditor";
import { PlacedOrder } from "../components/PlacedOrder";
import { ProviderTag } from "../components/Provider";
import { whoOf } from "../draft";
import { uk } from "../i18n";
import { OP } from "../permissions";
import type { Order } from "../types";

const t = uk.orders;

export default function OrderPage() {
  const { id = "new" } = useParams();
  const navigate = useNavigate();
  const qc = useQueryClient();
  const { can } = useAuth();
  // The id a new form got on its first save: the URL follows it, the editor stays mounted.
  const [created, setCreated] = useState<number | null>(null);
  const numeric = Number(id);
  const editingNew = id === "new" || (created !== null && numeric === created);

  const catalog = useQuery({ queryKey: ["orders", "catalog"], queryFn: ordersApi.catalog, staleTime: 5 * 60_000 });
  const order = useQuery({
    queryKey: ["orders", "order", numeric],
    queryFn: () => ordersApi.order(numeric),
    enabled: !editingNew && Number.isFinite(numeric) && numeric > 0,
  });

  // The draft whose editor is open. It keeps its own state, so a later refetch, failed or not, must not close it.
  const editing = useRef<number | null>(null);
  const cached = order.data;
  const opened = cached !== undefined && editing.current === cached.id;
  // A cached draft may be older than the server's: the editor would show old text and lose the next edit to a
  // revision conflict, so wait for the fetch this visit started. Offline (paused) the cached version is all there is.
  const checking = cached?.status === "draft" && !opened && !order.isFetchedAfterMount && order.fetchStatus === "fetching";

  const placed = (o: Order) => {
    qc.setQueryData(["orders", "order", o.id], o);
    void qc.invalidateQueries({ queryKey: ["orders", "drafts"] });
    setCreated(null);
    if (String(o.id) !== id) navigate(`/admin/orders/${o.id}`, { replace: true });
  };

  const back = (
    <Link to="/admin/orders?tab=orders" className="inline-flex min-h-touch items-center gap-1 hover:text-text-main">
      <ChevronLeft className="h-4 w-4" aria-hidden="true" />
      {t.back}
    </Link>
  );

  if (editingNew) {
    return (
      <div className="mx-auto max-w-[960px]">
        <PageHeader crumb={back} title={t.newOrder} meta={t.status.draft} />
        <DraftEditor
          key="new"
          initial={null}
          catalog={catalog.data}
          onCreated={(o) => {
            setCreated(o.id);
            void qc.invalidateQueries({ queryKey: ["orders", "drafts"] });
            navigate(`/admin/orders/${o.id}`, { replace: true });
          }}
          onPlaced={placed}
        />
      </div>
    );
  }

  if (order.isPending || checking) {
    return (
      <div className="mx-auto max-w-[960px]">
        <PageHeader crumb={back} title={t.loading} />
        <SkeletonRows rows={6} />
      </div>
    );
  }
  if (order.isError && !opened) {
    return (
      <div className="mx-auto max-w-[960px]">
        <PageHeader crumb={back} title={t.notFound} />
        <QueryError error={order.error} onRetry={() => void order.refetch()} />
      </div>
    );
  }

  const o = order.data;
  const title = whoOf(o) || t.noName;
  const ownDraft = o.status === "draft" && o.mine && can(OP.create);
  editing.current = ownDraft ? o.id : null;
  return (
    <div className="mx-auto max-w-[960px]">
      <PageHeader
        // The tag stands above the order; a draft's form has it as its first choice.
        crumb={
          <>
            {back}
            {!ownDraft && o.details.provider && (
              <span className="mb-2 mt-1 block">
                <ProviderTag name={o.details.provider} />
              </span>
            )}
          </>
        }
        title={title}
        meta={[o.details.contract_no && `${t.contract.summary} № ${o.details.contract_no}`, `${t.nav} №${o.id}`, t.status[o.status], o.organisation_name].filter(Boolean).join(" · ")}
      />
      {o.status === "draft" ? (
        ownDraft ? (
          <DraftEditor key={o.id} initial={o} catalog={catalog.data} onCreated={() => undefined} onPlaced={placed} />
        ) : (
          <p className="text-sm text-text-muted">{t.readOnlyDraft}</p>
        )
      ) : (
        <PlacedOrder order={o} catalog={catalog.data} onChange={(n) => qc.setQueryData(["orders", "order", n.id], n)} />
      )}
    </div>
  );
}
