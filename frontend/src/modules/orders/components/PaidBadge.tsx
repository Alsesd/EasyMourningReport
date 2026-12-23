import { Check } from "lucide-react";
import { uk } from "../i18n";
import type { Order } from "../types";

/** Whether a placed order is paid: it is as soon as a way of payment is recorded on it. */
export function PaidBadge({ order }: { order: Order }) {
  if (order.status !== "placed") return null;
  return order.details.payment ? (
    <span className="inline-flex shrink-0 items-center gap-1 rounded-control bg-primary-soft px-2 py-0.5 text-xs font-medium text-primary">
      <Check className="h-3.5 w-3.5" aria-hidden="true" />
      {uk.orders.paid}
    </span>
  ) : (
    <span className="shrink-0 rounded-control bg-surface-raised px-2 py-0.5 text-xs text-text-muted">{uk.orders.unpaid}</span>
  );
}
