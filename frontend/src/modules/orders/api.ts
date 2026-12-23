/** Order-desk API owned by this module (all under /api/v1/orders). */

import { api } from "@/platform/api/client";
import type { Availability, Catalog, Order, OrderInput, OrderSettings, Ranged, Ritual } from "./types";

const base = "/api/v1/orders";

export const ordersApi = {
  catalog: () => api.get<Catalog>(`${base}/catalog`),
  drafts: () => api.get<{ items: Order[] }>(`${base}/drafts`).then((r) => r.items),
  createDraft: (input: OrderInput) => api.post<Order>(`${base}/drafts`, input),
  saveDraft: (id: number, input: OrderInput) => api.put<Order>(`${base}/${id}/draft`, input),
  hold: (id: number) => api.post<Order>(`${base}/${id}/hold`, {}),
  release: (id: number) => api.delete<Order>(`${base}/${id}/hold`),
  /** Books the draft's slot to the end of its service date. */
  reserve: (id: number) => api.post<Order>(`${base}/${id}/reserve`, {}),
  /** `partial` places a short order: what is missing is asked for later. */
  complete: (id: number, revision: number, partial = false) => api.post<Order>(`${base}/${id}/complete`, partial ? { revision, partial } : { revision }),
  /** Nothing more is needed on a short order. */
  settle: (id: number) => api.post<Order>(`${base}/${id}/settle`, {}),
  remove: (id: number) => api.delete<{ message: string }>(`${base}/${id}`),
  order: (id: number) => api.get<Order>(`${base}/${id}`),
  /** The contract as an Excel file in the layout of the paper form (a plain link: the browser downloads it). */
  contractXlsxUrl: (id: number) => `${base}/${id}/contract.xlsx`,
  placed: (params: { from?: string; days?: number; status?: "all" | "action" }) => api.get<Ranged<Order>>(base, { params: { ...params } }),
  correct: (id: number, input: OrderInput) => api.post<Order>(`${base}/${id}/correction`, input),
  cancel: (id: number, reason: string) => api.post<Order>(`${base}/${id}/cancel`, { reason }),
  pay: (id: number, p: { payment: string; receipt_no: string; receipt_date: string }) => api.post<Order>(`${base}/${id}/payment`, p),
  setPrepared: (id: number, itemId: number, prepared: boolean) => api.put<Order>(`${base}/${id}/items/${itemId}/prepared`, { prepared }),
  preparation: (params: { from?: string; days?: number; unready?: boolean }) =>
    api.get<Ranged<Order>>(`${base}/preparation`, { params: { from: params.from, days: params.days, unready: params.unready ? 1 : undefined } }),
  rituals: (params: { from?: string; days?: number }) => api.get<Ranged<Ritual>>(`${base}/rituals`, { params: { ...params } }),
  availability: (date: string, order?: number) => api.get<Availability>(`${base}/availability`, { params: { date, order } }),
};

const settings = "/api/v1/order-settings";

export const orderSettingsApi = {
  get: () => api.get<OrderSettings>(settings),
  setNumbering: (org: number, n: { auto: boolean; prefix: string; next: number }) => api.put<OrderSettings>(`${settings}/numbering/${org}`, n),
  addProvider: (name: string) => api.post<OrderSettings>(`${settings}/providers`, { name }),
  setProvider: (id: number, p: { name: string; archived: boolean }) => api.put<OrderSettings>(`${settings}/providers/${id}`, p),
};

/** The machine-readable reason of a refused request ("revision_conflict", "busy_ritual", …), if the server sent one. */
export function errorCode(err: unknown): string {
  const data = (err as { data?: unknown } | null)?.data;
  return data && typeof data === "object" && "code" in data && typeof data.code === "string" ? data.code : "";
}
