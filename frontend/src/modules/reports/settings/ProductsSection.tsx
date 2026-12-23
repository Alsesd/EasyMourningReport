/** Product catalogue: create, rename, (de)activate, change prices, import from Excel, archive. */

import { useState, useEffect, useRef, useMemo, useId } from "react";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { reportsApi } from "@/modules/reports/api";
import { uk, formatCurrency, formatMoney, parseCents } from "@/modules/reports/i18n";
import { cn } from "@/ui/utils";
import type { AdminSectionProps } from "@/platform/modules";
import type { ProductKind } from "@/platform/api/types";
import { Card, CardHeader, CardTitle, CardContent } from "@/ui/Card";
import { LedgerSection } from "@/ui/LedgerSection";
import { Button } from "@/ui/Button";
import { Input } from "@/ui/Input";
import { AnimatedCollapse } from "@/ui/AnimatedCollapse";
import { QueryError } from "@/ui/QueryError";
import { useConfirm } from "@/ui/ConfirmDialog";
import { Select } from "@/ui/Select";
import { Plus, Search, Upload, ChevronDown, ChevronUp, History, Archive, RotateCcw, Trash2 } from "lucide-react";

/**
 * Merge fresh server values into an edit buffer: an entry the admin has edited (it differs from the server value the
 * buffer was last seeded from) stays; every other entry takes the server's new value. So an activation, a restore or
 * another admin's rename shows up instead of an old local value with a pending «Зберегти».
 */
function mergeBuffer<T>(prev: Record<number, T>, server: Record<number, T>, seeded: Record<number, T>): Record<number, T> {
  const next = { ...server };
  for (const [key, value] of Object.entries(prev) as [string, T][]) {
    const id = Number(key);
    if (id in server && id in seeded && value !== seeded[id]) next[id] = value;
  }
  return next;
}

const t = uk.settings.products;

const normalize = (v: string) =>
  String(v || "")
    .normalize("NFD")
    .replace(/[\u0300-\u036f]/g, "")
    .toLowerCase()
    .trim()
    .replace(/\s+/g, " ");

export default function ProductsSection({ notify }: AdminSectionProps) {
  const queryClient = useQueryClient();

  // ----------------------------------------------------
  // PRODUCTS TAB STATE
  // ----------------------------------------------------
  const [productSearch, setProductSearch] = useState("");
  const [createProductOpen, setCreateProductOpen] = useState(false);
  const [newProductName, setNewProductName] = useState("");
  const [newProductPrice, setNewProductPrice] = useState("");
  const [newProductKind, setNewProductKind] = useState<ProductKind>("goods");
  const [newProductFree, setNewProductFree] = useState(false);

  const [expandedPriceId, setExpandedPriceId] = useState<number | null>(null);
  const [priceInput, setPriceInput] = useState<Record<number, string>>({});
  const [nameInput, setNameInput] = useState<Record<number, string>>({});
  const [activeInput, setActiveInput] = useState<Record<number, boolean>>({});
  const [kindInput, setKindInput] = useState<Record<number, ProductKind>>({});
  const [freeInput, setFreeInput] = useState<Record<number, boolean>>({});

  const fileInputRef = useRef<HTMLInputElement>(null);
  // The server values the edit buffers were last seeded from (see mergeBuffer).
  const seeded = useRef<{ price: Record<number, string>; name: Record<number, string>; active: Record<number, boolean>; kind: Record<number, ProductKind>; free: Record<number, boolean> }>({ price: {}, name: {}, active: {}, kind: {}, free: {} });
  const newNameId = useId();
  const newPriceId = useId();
  const newKindId = useId();
  const [fileName, setFileName] = useState("");

  // Queries
  const { data: productsData, isLoading: productsLoading, isError: productsFailed, error: productsError, refetch: refetchProducts } = useQuery({
    queryKey: ["adminProducts"],
    queryFn: () => reportsApi.products(),
  });

  const products = useMemo(() => productsData || [], [productsData]);

  // Mutations - Products
  const createProductMutation = useMutation({
    mutationFn: (data: { name: string; price?: string; kind: ProductKind; free_price?: boolean }) =>
      reportsApi.createProduct(data),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["adminProducts"] });
      setNewProductName("");
      setNewProductPrice("");
      setNewProductKind("goods");
      setNewProductFree(false);
      setCreateProductOpen(false);
      notify(t.added);
    },
    onError: (err: Error) => notify(err.message || t.addFailed, "err"),
  });

  const updateProductMutation = useMutation({
    mutationFn: (data: { id: number; name: string; price: string; active: boolean; kind: ProductKind; free_price?: boolean }) =>
      reportsApi.updateProduct(data.id, { name: data.name, price: data.price, active: data.active, kind: data.kind, ...(data.free_price === undefined ? {} : { free_price: data.free_price }) }),
    onSuccess: (updated) => {
      queryClient.invalidateQueries({ queryKey: ["adminProducts"] });
      // The saved values are the buffer's new baseline: no stale «Активний» or name is left behind.
      setNameInput((prev) => ({ ...prev, [updated.id]: updated.name }));
      setActiveInput((prev) => ({ ...prev, [updated.id]: updated.active }));
      setKindInput((prev) => ({ ...prev, [updated.id]: updated.kind }));
      setFreeInput((prev) => ({ ...prev, [updated.id]: Boolean(updated.free_price) }));
      // Switching the free price on or off changes the price too.
      setPriceInput((prev) => ({ ...prev, [updated.id]: formatMoney(updated.price_cents) }));
      seeded.current = {
        ...seeded.current,
        name: { ...seeded.current.name, [updated.id]: updated.name },
        active: { ...seeded.current.active, [updated.id]: updated.active },
        kind: { ...seeded.current.kind, [updated.id]: updated.kind },
        free: { ...seeded.current.free, [updated.id]: Boolean(updated.free_price) },
        price: { ...seeded.current.price, [updated.id]: formatMoney(updated.price_cents) },
      };
      notify(t.saved);
    },
    onError: (err: Error) => notify(err.message || t.saveFailed, "err"),
  });

  const updatePriceMutation = useMutation({
    mutationFn: (data: { id: number; price: string }) =>
      reportsApi.updateProductPrice(data.id, data.price),
    onSuccess: (updated) => {
      queryClient.invalidateQueries({ queryKey: ["adminProducts"] });
      setPriceInput((prev) => ({ ...prev, [updated.id]: formatMoney(updated.price_cents) }));
      notify(t.priceSaved);
    },
    onError: (err: Error) => notify(err.message || t.priceFailed, "err"),
  });

  const deleteProductMutation = useMutation({
    mutationFn: (id: number) => reportsApi.deleteProduct(id),
    onSuccess: (res) => {
      queryClient.invalidateQueries({ queryKey: ["adminProducts"] });
      notify(res?.message || t.deleted);
    },
    onError: (err: Error) => notify(err.message || t.deleteFailed, "err"),
  });

  const restoreProductMutation = useMutation({
    mutationFn: (id: number) => reportsApi.restoreProduct(id),
    onSuccess: (res) => {
      queryClient.invalidateQueries({ queryKey: ["adminProducts"] });
      notify(res?.message || t.restored);
    },
    onError: (err: Error) => notify(err.message || t.restoreFailed, "err"),
  });

  const importProductsMutation = useMutation({
    mutationFn: (formData: FormData) =>
      reportsApi.importProducts(formData),
    onSuccess: (res) => {
      queryClient.invalidateQueries({ queryKey: ["adminProducts"] });
      if (fileInputRef.current) fileInputRef.current.value = "";
      setFileName("");
      notify(res?.message || t.imported);
    },
    onError: (err: Error) => notify(err.message || t.importFailed, "err"),
  });

  const { ask, dialog: confirmDialog } = useConfirm(uk.store.cancelButton);
  /** Delete an unused product, archive a used one. `keepsData`: the active list also says the report data stays. */
  const askDelete = (p: (typeof products)[number], keepsData: boolean) => {
    const isUsed = p.used_count > 0;
    ask({
      title: isUsed ? t.archiveTitle : t.deleteTitle,
      description: isUsed
        ? t.archiveText(p.name, p.used_count, keepsData)
        : t.deleteText(p.name),
      actionLabel: isUsed ? t.archiveAction : t.deleteAction,
      onConfirm: () => deleteProductMutation.mutate(p.id),
    });
  };

  // Initialize input buffers when products/stores load
  useEffect(() => {
    if (products.length > 0) {
      const pMap: Record<number, string> = {};
      const nMap: Record<number, string> = {};
      const aMap: Record<number, boolean> = {};
      const kMap: Record<number, ProductKind> = {};
      const fMap: Record<number, boolean> = {};
      products.forEach((p) => {
        pMap[p.id] = formatMoney(p.price_cents);
        nMap[p.id] = p.name;
        aMap[p.id] = p.active;
        kMap[p.id] = p.kind;
        fMap[p.id] = Boolean(p.free_price);
      });
      const old = seeded.current;
      seeded.current = { price: pMap, name: nMap, active: aMap, kind: kMap, free: fMap };
      setPriceInput((prev) => mergeBuffer(prev, pMap, old.price));
      setNameInput((prev) => mergeBuffer(prev, nMap, old.name));
      setActiveInput((prev) => mergeBuffer(prev, aMap, old.active));
      setKindInput((prev) => mergeBuffer(prev, kMap, old.kind));
      setFreeInput((prev) => mergeBuffer(prev, fMap, old.free));
    }
  }, [products]);

  // Filter products by search query
  const queryNormalized = normalize(productSearch);
  const filteredProducts = products.filter((p) => {
    if (!queryNormalized) return true;
    return normalize(nameInput[p.id] || p.name).includes(queryNormalized);
  });

  const activeProducts = filteredProducts.filter((p) => !p.archived && p.active);
  const inactiveProducts = filteredProducts.filter((p) => !p.archived && !p.active);
  const archivedProducts = filteredProducts.filter((p) => p.archived);

  return (
    <>
        <div className="space-y-6">
          {/* Action bar */}
          <div className="flex flex-col sm:flex-row items-stretch sm:items-center justify-between gap-3">
            <div className="relative flex-1">
              <Search className="absolute left-3 top-1/2 -translate-y-1/2 h-4 w-4 text-text-muted pointer-events-none" aria-hidden="true" />
              <Input
                type="search"
                aria-label={t.searchLabel}
                value={productSearch}
                onChange={(e) => setProductSearch(e.target.value)}
                placeholder={t.searchPlaceholder}
                className="pl-9 h-11"
              />
            </div>

            <div className="flex items-center space-x-2 shrink-0">
              <Button
                variant="primary"
                className="min-h-touch"
                onClick={() => setCreateProductOpen(!createProductOpen)}
              >
                <Plus className="h-4 w-4 mr-1.5" />
                {createProductOpen ? uk.common.cancel : t.create}
              </Button>
            </div>
          </div>

          {/* Create Product Form Foldout */}
          <AnimatedCollapse open={createProductOpen}>
            <div className="pt-1 pb-1">
              <Card className="border-t-2 border-t-primary">
                <CardHeader className="p-4 sm:p-5 border-b border-border">
                  <CardTitle className="text-base">{t.newTitle}</CardTitle>
                </CardHeader>
                <CardContent className="p-4 sm:p-5">
                  <form
                    onSubmit={(e) => {
                      e.preventDefault();
                      if (!newProductName.trim() || (!newProductFree && !newProductPrice.trim())) return;
                      createProductMutation.mutate({
                        name: newProductName.trim(),
                        kind: newProductKind,
                        ...(newProductFree ? { free_price: true } : { price: newProductPrice.trim() }),
                      });
                    }}
                    className="flex flex-col sm:flex-row items-stretch sm:items-end gap-3"
                  >
                    <div className="flex-1 space-y-1.5">
                      <label htmlFor={newNameId} className="block text-xs font-medium text-text-muted">{t.name}</label>
                      <Input
                        id={newNameId}
                        value={newProductName}
                        onChange={(e) => setNewProductName(e.target.value)}
                        placeholder={t.namePlaceholder}
                        maxLength={100}
                        required
                        className="h-11"
                      />
                    </div>

                    <div className="w-full sm:w-40 space-y-1.5">
                      <label htmlFor={newPriceId} className="block text-xs font-medium text-text-muted">{t.price}</label>
                      <Input
                        id={newPriceId}
                        value={newProductFree ? "" : newProductPrice}
                        disabled={newProductFree}
                        onChange={(e) => setNewProductPrice(e.target.value)}
                        placeholder={newProductFree ? "—" : "0.00"}
                        inputMode="decimal"
                        required={!newProductFree}
                        className="h-11 font-mono"
                      />
                    </div>

                    <div className="w-full sm:w-36 space-y-1.5">
                      <label htmlFor={newKindId} className="block text-xs font-medium text-text-muted">{t.kind}</label>
                      <Select
                        id={newKindId}
                        value={newProductKind}
                        onChange={(e) => setNewProductKind(e.target.value as ProductKind)}
                      >
                        <option value="goods">{t.kindGoods}</option>
                        <option value="service">{t.kindService}</option>
                      </Select>
                    </div>

                    <label className="flex min-h-touch shrink-0 cursor-pointer items-center gap-2 text-sm text-text-main">
                      <input
                        type="checkbox"
                        checked={newProductFree}
                        onChange={(e) => setNewProductFree(e.target.checked)}
                        className="h-4 w-4 rounded-sm border-border text-primary"
                      />
                      {t.freePrice}
                    </label>

                    <Button
                      type="submit"
                      className="min-h-touch shrink-0"
                      disabled={createProductMutation.isPending}
                    >
                      {createProductMutation.isPending ? t.adding : t.add}
                    </Button>
                  </form>
                  <p className="mt-2 text-xs text-text-muted">{t.kindHint} {t.freePriceHint}</p>
                </CardContent>
              </Card>
            </div>
          </AnimatedCollapse>

          {/* Excel Import Card */}
          <section aria-labelledby="products-import-title" className="border-l-2 border-border pl-4">
            <h2 id="products-import-title" className="flex items-center gap-2 font-sans text-[0.9375rem] font-medium text-text-main">
              <Upload className="h-4 w-4 text-primary" aria-hidden="true" />
              {t.importTitle}
            </h2>
            <div className="mt-2">
              <form
                onSubmit={(e) => {
                  e.preventDefault();
                  if (!fileInputRef.current?.files?.[0]) return;
                  const fd = new FormData();
                  fd.append("file", fileInputRef.current.files[0]);
                  importProductsMutation.mutate(fd);
                }}
                className="flex flex-col sm:flex-row items-stretch sm:items-center gap-3"
              >
                {/* The native file control renders in the browser's language; this label replaces its look. */}
                <label className="flex flex-1 min-h-touch cursor-pointer items-center gap-3 rounded-control border border-border bg-surface p-1 pr-3 focus-within:border-primary focus-within:ring-1 focus-within:ring-primary">
                  <input
                    ref={fileInputRef}
                    type="file"
                    name="file"
                    accept=".xlsx,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
                    required
                    className="sr-only"
                    onChange={(e) => setFileName(e.target.files?.[0]?.name ?? "")}
                  />
                  <span className="rounded-control bg-surface-raised px-4 py-2 text-sm font-medium text-text-main">{t.chooseFile}</span>
                  <span className={`truncate text-sm ${fileName ? "text-text-main" : "text-text-muted"}`}>
                    {fileName || t.noFile}
                  </span>
                </label>
                <Button
                  type="submit"
                  variant="outline"
                  className="min-h-touch shrink-0"
                  disabled={importProductsMutation.isPending}
                >
                  {importProductsMutation.isPending ? t.importing : t.import}
                </Button>
              </form>
              <p className="text-xs text-text-muted mt-2">
                {t.importHint}
              </p>
            </div>
          </section>

          {/* Active Products List */}
          <LedgerSection
            id="products-active"
            title={t.active(activeProducts.length)}
            actions={productsLoading ? <span className="text-sm text-text-muted">{uk.common.loading}</span> : undefined}
          >
            <div className="divide-y divide-border">
              {productsFailed && !productsData ? (
                <QueryError error={productsError} onRetry={() => void refetchProducts()} className="px-1" />
              ) : activeProducts.length === 0 ? (
                <div className="px-1 py-8 text-sm text-text-muted">
                  {productSearch ? t.noMatches : t.noActive}
                </div>
              ) : (
                activeProducts.map((p) => {
                  const isPriceOpen = expandedPriceId === p.id;
                  const currentEditName = nameInput[p.id] ?? p.name;
                  const currentEditActive = activeInput[p.id] ?? p.active;
                  const currentEditKind = kindInput[p.id] ?? p.kind;
                  const currentEditFree = freeInput[p.id] ?? Boolean(p.free_price);
                  const currentEditPrice = priceInput[p.id] ?? formatMoney(p.price_cents);

                  const hasNameOrActiveChanged =
                    currentEditName.trim() !== p.name || currentEditActive !== p.active || currentEditKind !== p.kind;

                  const enteredCents = parseCents(currentEditPrice);
                  const hasPriceChanged =
                    isPriceOpen && !isNaN(enteredCents) && enteredCents !== p.price_cents;
                  const freeChanged = currentEditFree !== Boolean(p.free_price);
                  // A fixed price again needs a price; a free one needs none.
                  const canSavePrice = freeChanged ? currentEditFree || enteredCents > 0 : !currentEditFree && hasPriceChanged;

                  return (
                    <div key={p.id} data-product-id={p.id} className="px-1 py-4">
                      <div className="flex flex-col lg:flex-row lg:items-center justify-between gap-4">
                        {/* Name & Active toggle */}
                        <div className="flex-1 flex flex-col sm:flex-row sm:items-center gap-3">
                          <Input
                            aria-label={t.nameOf(p.name)}
                            value={currentEditName}
                            onChange={(e) =>
                              setNameInput((prev) => ({ ...prev, [p.id]: e.target.value }))
                            }
                            className="font-medium h-11"
                            maxLength={100}
                          />

                          <label className="flex items-center space-x-2 text-xs text-text-muted shrink-0 cursor-pointer min-h-touch">
                            <input
                              type="checkbox"
                              checked={currentEditActive}
                              onChange={(e) =>
                                setActiveInput((prev) => ({ ...prev, [p.id]: e.target.checked }))
                              }
                              className="h-4 w-4 rounded-sm border-border text-primary"
                            />
                            <span>{t.activeFlag}</span>
                          </label>

                          <Select
                            aria-label={t.kindOf(p.name)}
                            value={currentEditKind}
                            onChange={(e) =>
                              setKindInput((prev) => ({ ...prev, [p.id]: e.target.value as ProductKind }))
                            }
                            className="w-auto shrink-0 text-sm sm:w-32"
                          >
                            <option value="goods">{t.kindGoods}</option>
                            <option value="service">{t.kindService}</option>
                          </Select>
                        </div>

                        {/* Price toggle & metadata */}
                        <div className="flex items-center space-x-3 shrink-0">
                          <span className="hidden w-20 text-xs text-text-muted sm:inline">
                            {t.usedIn(p.used_count)}
                          </span>

                          <button
                            type="button"
                            onClick={() => setExpandedPriceId(isPriceOpen ? null : p.id)}
                            className="flex min-h-touch w-50 items-center justify-between gap-2 rounded-control border border-border bg-surface px-3 py-2 text-sm font-medium transition-colors hover:border-text-muted/50"
                            aria-expanded={isPriceOpen}
                          >
                            <span className="figure flex-1 text-left font-semibold text-text-main">
                              {p.free_price ? t.freePrice : formatCurrency(p.price_cents)}
                            </span>
                            <span className="text-xs text-text-muted">
                              {isPriceOpen ? uk.common.close : t.change}
                            </span>
                            {isPriceOpen ? (
                              <ChevronUp className="h-4 w-4 text-text-muted" />
                            ) : (
                              <ChevronDown className="h-4 w-4 text-text-muted" />
                            )}
                          </button>

                          {hasNameOrActiveChanged && (
                            <Button
                              size="sm"
                              variant="primary"
                              className="min-h-touch animate-scale-in"
                              disabled={updateProductMutation.isPending}
                              onClick={() =>
                                updateProductMutation.mutate({
                                  id: p.id,
                                  name: currentEditName.trim(),
                                  price: formatMoney(p.price_cents),
                                  active: currentEditActive,
                                  kind: currentEditKind,
                                })
                              }
                            >
                              {uk.common.save}
                            </Button>
                          )}

                          <Button
                            size="icon"
                            variant="ghost"
                            className="text-destructive hover:bg-destructive/10 min-h-touch min-w-touch"
                            title={t.deleteOrArchive}
                            aria-label={`${t.deleteOrArchive}: ${p.name}`}
                            onClick={() => askDelete(p, true)}
                          >
                            <Trash2 className="h-4 w-4" aria-hidden="true" />
                          </Button>
                        </div>
                      </div>

                      {/* Price Editor Foldout */}
                      <AnimatedCollapse open={isPriceOpen}>
                        <div className="mt-4 space-y-3 border-l-2 border-primary bg-surface-raised/60 p-4">
                          <label className="flex min-h-touch w-fit cursor-pointer items-center gap-2 text-sm text-text-main">
                            <input
                              type="checkbox"
                              aria-label={t.freePriceOf(p.name)}
                              checked={currentEditFree}
                              onChange={(e) => {
                                const free = e.target.checked;
                                setFreeInput((prev) => ({ ...prev, [p.id]: free }));
                                setPriceInput((prev) => ({ ...prev, [p.id]: p.free_price ? "" : formatMoney(p.price_cents) }));
                              }}
                              className="h-4 w-4 rounded-sm border-border text-primary"
                            />
                            {t.freePrice}
                          </label>
                          {currentEditFree && <p className="text-xs text-text-muted">{t.freePriceHint}</p>}
                          <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
                            <div className={cn("flex items-center space-x-2", currentEditFree && "hidden")}>
                              <label htmlFor={`product-price-${p.id}`} className="text-xs font-medium text-text-muted whitespace-nowrap">
                                {t.newPrice}
                              </label>
                              <div className="relative w-36">
                                <Input
                                  id={`product-price-${p.id}`}
                                  value={currentEditPrice}
                                  onChange={(e) =>
                                    setPriceInput((prev) => ({ ...prev, [p.id]: e.target.value }))
                                  }
                                  inputMode="decimal"
                                  className="h-11 pr-7 font-mono font-bold"
                                />
                                <span className="absolute right-2.5 top-1/2 -translate-y-1/2 text-xs font-bold text-text-muted">
                                  ₴
                                </span>
                              </div>
                            </div>

                            <Button
                              size="sm"
                              variant="primary"
                              className="transition-all"
                              disabled={!canSavePrice || updatePriceMutation.isPending || updateProductMutation.isPending}
                              onClick={() =>
                                freeChanged
                                  ? updateProductMutation.mutate({
                                      id: p.id,
                                      name: currentEditName.trim(),
                                      price: currentEditFree ? formatMoney(p.price_cents) : currentEditPrice,
                                      active: currentEditActive,
                                      kind: currentEditKind,
                                      free_price: currentEditFree,
                                    })
                                  : updatePriceMutation.mutate({ id: p.id, price: currentEditPrice })
                              }
                            >
                              {t.savePrice}
                            </Button>
                          </div>

                          {/* Price History Chips */}
                          {(() => {
                            const monthPrices = p.month_prices_cents || [];
                            if (p.free_price || monthPrices.length === 0) return null;
                            const displayPrices =
                              monthPrices.length > 2
                                ? [monthPrices[0], monthPrices[monthPrices.length - 1]]
                                : monthPrices;
                            return (
                              <div className="space-y-1.5 pt-1">
                                <div className="text-[0.6875rem] font-semibold text-text-muted flex items-center space-x-1">
                                  <History className="h-3 w-3" />
                                  <span>{t.priceHistory}</span>
                                </div>
                                <div className="flex flex-wrap gap-1.5">
                                  {displayPrices.map((price, idx) => {
                                    const isLast = idx === displayPrices.length - 1;
                                    return (
                                      <span
                                        key={idx}
                                        className={`inline-flex items-center px-2 py-0.5 rounded text-xs font-mono tabular-nums ${
                                          isLast
                                            ? "bg-primary/10 text-primary border border-primary/30 font-semibold"
                                            : "bg-surface border border-border text-text-muted"
                                        }`}
                                      >
                                        {formatCurrency(price)}
                                        <span className="ml-1 text-[0.625rem] font-normal font-sans opacity-75">
                                          {displayPrices.length === 1
                                            ? t.priceWholeMonth
                                            : idx === 0
                                            ? t.priceBefore
                                            : t.priceNow}
                                        </span>
                                      </span>
                                    );
                                  })}
                                </div>
                              </div>
                            );
                          })()}

                          <p className="text-[0.6875rem] text-text-muted">
                            {t.priceNote}
                          </p>
                        </div>
                      </AnimatedCollapse>
                    </div>
                  );
                })
              )}
            </div>
          </LedgerSection>

          {/* Inactive Products List */}
          {inactiveProducts.length > 0 && (
            <LedgerSection id="products-inactive" title={t.inactive(inactiveProducts.length)}>
              <div className="divide-y divide-border">
                {inactiveProducts.map((p) => (
                  <div key={p.id} className="flex items-center justify-between gap-4 px-1 py-3">
                    <div>
                      <div className="font-medium text-text-muted">{p.name}</div>
                      <div className="text-xs text-text-muted mt-0.5">
                        {p.free_price ? t.freePrice : <>{t.priceLabel} <span className="figure">{formatCurrency(p.price_cents)}</span></>}, {t.usedInLower(p.used_count)}
                      </div>
                    </div>

                    <div className="flex items-center space-x-2">
                      <Button
                        size="sm"
                        variant="outline"
                        className="min-h-touch"
                        onClick={() =>
                          updateProductMutation.mutate({
                            id: p.id,
                            name: p.name,
                            price: formatMoney(p.price_cents),
                            active: true,
                            kind: p.kind,
                          })
                        }
                      >
                        {t.activate}
                      </Button>
                      <Button
                        size="icon"
                        variant="ghost"
                        className="text-destructive hover:bg-destructive/10 min-h-touch min-w-touch"
                        title={t.deleteOrArchive}
                        aria-label={`${t.deleteOrArchive}: ${p.name}`}
                        onClick={() => askDelete(p, false)}
                      >
                        <Trash2 className="h-4 w-4" aria-hidden="true" />
                      </Button>
                    </div>
                  </div>
                ))}
              </div>
            </LedgerSection>
          )}

          {/* Archived Products Section */}
          {archivedProducts.length > 0 && (
            <details className="group border-t border-border">
              <summary className="flex min-h-[48px] cursor-pointer list-none items-center gap-2 px-1 text-sm font-medium text-text-muted [&::-webkit-details-marker]:hidden">
                <Archive className="h-4 w-4" aria-hidden="true" />
                <span>{t.archive(archivedProducts.length)}</span>
              </summary>
              <div className="divide-y divide-border border-l-2 border-border pl-3">
                {archivedProducts.map((p) => (
                  <div key={p.id} className="flex items-center justify-between gap-4 py-3">
                    <span className="text-sm text-text-muted">{p.name}</span>
                    <Button
                      size="sm"
                      variant="outline"
                      className="min-h-touch"
                      onClick={() => restoreProductMutation.mutate(p.id)}
                    >
                      <RotateCcw className="h-4 w-4 mr-1.5" />
                      {t.restore}
                    </Button>
                  </div>
                ))}
              </div>
            </details>
          )}
        </div>

      {confirmDialog}
    </>
  );
}
