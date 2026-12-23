/**
 * What the desk usually adds next: the catalogue in the order of the owner's paper price list. Names are matched by their
 * stems, so the catalogue may word them its own way; what the list does not know follows in the catalogue's order.
 */

import type { CatalogEntry, ProductKind } from "./types";

const usual: Record<ProductKind, RegExp[]> = {
  service: [/оформлення.*(договор|замовлен)/, /коп(ка|ання).*могил/, /катафалк/, /доставка.*(предм|ритуал|належн)/, /перенес/, /автобус/, /ритуал|обряд/, /організація/],
  goods: [/^труна/, /табличка/, /хрест/, /покривало/, /подушка/, /рушник/, /вінок/, /стрічка/, /хуст|платок/],
};

/** Up to `limit` entries to offer: one of each usual kind that the order does not have yet, then the rest. */
export function suggest(kind: ProductKind, catalog: CatalogEntry[], chosen: { product_id: number | null; name: string }[], limit: number): CatalogEntry[] {
  const low = (s: string) => s.toLocaleLowerCase("uk");
  const has = new Set(chosen.map((l) => l.product_id));
  const known = new Set<number>();
  const first: CatalogEntry[] = [];
  for (const re of usual[kind]) {
    const all = catalog.filter((p) => !known.has(p.id) && re.test(low(p.name)));
    for (const p of all) known.add(p.id);
    if (chosen.some((l) => re.test(low(l.name)))) continue;
    // The least expensive variant, and not the children's one: a dearer choice is the family's, through the search.
    const adult = all.filter((p) => !low(p.name).includes("дитяч"));
    const pick = (adult.length > 0 ? adult : all).reduce<CatalogEntry | undefined>((best, p) => (best && (best.price_cents ?? Infinity) <= (p.price_cents ?? Infinity) ? best : p), undefined);
    if (pick && !has.has(pick.id)) first.push(pick);
  }
  return [...first, ...catalog.filter((p) => !known.has(p.id) && !has.has(p.id))].slice(0, limit);
}
