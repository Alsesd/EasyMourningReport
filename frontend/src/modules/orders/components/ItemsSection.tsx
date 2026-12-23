/**
 * Goods or services of an order: a search box with the 3 closest catalogue entries (name and price) and the lines.
 * Prices come from the catalogue and cannot be typed; a line whose catalogue price changed offers «Оновити ціну». Only a
 * product without a fixed price («Доплата») has a field for its amount.
 */

import { useMemo } from "react";
import { Plus, X } from "lucide-react";
import { createProductSearch } from "@/platform/search/productSearch";
import { Button } from "@/ui/Button";
import { Combobox } from "@/ui/Combobox";
import { MoneyField } from "./MoneyField";
import { QuantityStepper } from "@/ui/QuantityStepper";
import { TimeField } from "@/ui/TimeField";
import { cn } from "@/ui/utils";
import { addProduct, problemFor, type OrderForm } from "../draft";
import { formatCurrency, uk } from "../i18n";
import { suggest } from "../suggest";
import type { CatalogEntry, Problem, ProductKind } from "../types";

const t = uk.orders;

/** Suggestions shown while typing (owner: the 3 closest). */
export const SUGGESTIONS = 3;
/** What is usually added next, one press each. */
const USUAL = 5;

const priceText = (p: CatalogEntry) => (p.free_price ? t.freePrice : p.price_cents == null ? t.noPrice : formatCurrency(p.price_cents));

type Update = (change: (f: OrderForm) => OrderForm, mode?: "text" | "now") => void;

export function ItemsSection({
  kind,
  form,
  update,
  catalog,
  problems,
  disabled,
}: {
  kind: ProductKind;
  form: OrderForm;
  update: Update;
  catalog: CatalogEntry[];
  problems: Problem[];
  disabled?: boolean;
}) {
  const index = useMemo(() => createProductSearch(catalog, (p) => p.name), [catalog]);
  const lines = form.lines.map((l, i) => ({ l, i })).filter(({ l }) => (kind === "service" ? l.kind === "service" : l.kind !== "service"));
  const goods = kind !== "service";
  const usual = disabled ? [] : suggest(kind, catalog, lines.map(({ l }) => l), USUAL);

  return (
    <div className="space-y-3">
      {!disabled && (
        <Combobox<CatalogEntry>
          label={goods ? t.searchGoods : t.searchServices}
          placeholder={t.searchPlaceholder}
          items={catalog}
          value={null}
          onChange={(p) => p && update((f) => addProduct(f, p, kind))}
          getKey={(p) => p.id}
          getLabel={(p) => p.name}
          renderMeta={(p) => priceText(p)}
          search={(q) => index.search(q, SUGGESTIONS)}
          limit={SUGGESTIONS}
        />
      )}
      {usual.length > 0 && (
        <div role="group" aria-label={goods ? t.usualGoods : t.usualServices} className="flex flex-wrap gap-2">
          {usual.map((p) => (
            <button
              key={p.id}
              type="button"
              onClick={() => update((f) => addProduct(f, p, kind))}
              className="inline-flex min-h-touch items-center gap-1.5 rounded-control border border-border bg-surface px-3 py-1.5 text-left text-sm text-text-main transition-colors hover:border-primary focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-primary"
            >
              <Plus className="h-4 w-4 shrink-0 text-primary" aria-hidden="true" />
              <span>{p.name}</span>
              <span className="figure whitespace-nowrap text-text-muted">{priceText(p)}</span>
            </button>
          ))}
        </div>
      )}
      {lines.length === 0 ? (
        <p className="text-sm text-text-muted">{goods ? t.noGoods : t.noServices}</p>
      ) : (
        <ul className="divide-y divide-border rounded-card border border-border">
          {lines.map(({ l, i }) => {
            const problem = problemFor(problems, `items.${i}`);
            const newPrice = l.catalog_price_cents != null && l.catalog_price_cents !== l.unit_price_cents && !l.refresh_price;
            return (
              <li key={l.key} className="flex flex-wrap items-center gap-x-4 gap-y-2 p-3">
                <div className="min-w-0 grow basis-[calc(100%-4rem)] sm:min-w-48 sm:flex-1">
                  <p className="font-medium text-text-main">{l.name}</p>
                  {l.free_price && !disabled ? (
                    <MoneyField
                      label={t.amountOf(l.name)}
                      cents={l.unit_price_cents}
                      onChange={(cents) => update((f) => ({ ...f, lines: f.lines.map((x) => (x.key === l.key ? { ...x, unit_price_cents: cents } : x)) }), "text")}
                    />
                  ) : (
                    <p className={cn("figure text-sm", l.unit_price_cents > 0 ? "text-text-muted" : "text-destructive")}>
                      {l.unit_price_cents > 0 ? formatCurrency(l.unit_price_cents) : t.noPrice}
                      {l.refresh_price && <span className="ml-2 text-primary">· {t.priceWillRefresh}</span>}
                    </p>
                  )}
                  {newPrice && (
                    <p className="flex flex-wrap items-center gap-2 text-sm text-attention">
                      {t.newPrice(formatCurrency(l.catalog_price_cents))}
                      {!disabled && (
                        <Button
                          type="button"
                          variant="ghost"
                          size="sm"
                          onClick={() => update((f) => ({ ...f, lines: f.lines.map((x) => (x.key === l.key ? { ...x, refresh_price: true, unit_price_cents: x.catalog_price_cents ?? x.unit_price_cents } : x)) }))}
                        >
                          {t.refreshPrice}
                        </Button>
                      )}
                    </p>
                  )}
                  {problem && <p className="text-sm text-destructive">{problem}</p>}
                </div>
                {!disabled && (
                  <Button type="button" variant="ghost" size="icon" className="-mr-2 self-start sm:order-3 sm:mr-0 sm:self-center" aria-label={t.removeLine(l.name)} onClick={() => update((f) => ({ ...f, lines: f.lines.filter((x) => x.key !== l.key) }))}>
                    <X className="h-4 w-4" aria-hidden="true" />
                  </Button>
                )}
                {goods && (
                  <div className="order-1 w-full sm:w-36">
                    <TimeField
                      aria-label={`${t.readyBy}: ${l.name}`}
                      placeholder={t.readyBy}
                      title={t.readyByHint}
                      value={l.ready_by}
                      disabled={disabled}
                      className="figure"
                      onChange={(v) => update((f) => ({ ...f, lines: f.lines.map((x) => (x.key === l.key ? { ...x, ready_by: v } : x)) }), "text")}
                    />
                  </div>
                )}
                <QuantityStepper
                  className="sm:order-2"
                  value={l.quantity}
                  min={1}
                  max={100000}
                  disabled={disabled}
                  label={`${t.quantity}: ${l.name}`}
                  onChange={(q) => update((f) => ({ ...f, lines: f.lines.map((x) => (x.key === l.key ? { ...x, quantity: Math.max(1, q) } : x)) }), "text")}
                />
                <span className="figure ml-auto w-28 text-right font-medium text-text-main sm:order-2 sm:ml-0">{formatCurrency(l.unit_price_cents * l.quantity)}</span>
              </li>
            );
          })}
        </ul>
      )}
    </div>
  );
}
