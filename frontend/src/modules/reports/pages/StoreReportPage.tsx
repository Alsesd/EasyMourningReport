import { SkeletonRows } from "@/ui/Skeleton";
import { useState, useEffect, useMemo, useCallback, useRef } from "react";
import { useSearchParams } from "react-router-dom";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { ApiError } from "@/platform/api/client";
import { reportsApi } from "@/modules/reports/api";
import { useAuth } from "@/platform/auth/AuthContext";
import type { ReportLineDTO, ReportSaveDTO, DayReportDTO, MonthDaysDTO } from "@/platform/api/types";
import { uk, formatCurrency, formatPeriodReadable, formatDayReadable, formatDateTime, shiftPeriod } from "@/modules/reports/i18n";
import { DayStrip, defaultView } from "@/modules/reports/components/DayStrip";
import { Button } from "@/ui/Button";
import { StatusPill } from "@/modules/reports/components/StatusPill";
import { Signature } from "@/modules/reports/components/Signature";
import { MissedBadge } from "@/modules/reports/components/MissedBadge";
import { AnimatedCollapse } from "@/ui/AnimatedCollapse";
import { QuantityStepper } from "@/ui/QuantityStepper";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
  DialogFooter,
} from "@/ui/Dialog";
import { saveLocalDraft, loadLocalDraft, clearLocalDraft } from "@/platform/offline/offlineDrafts";
import {
  ChevronLeft,
  ChevronRight,
  AlertCircle,
  CheckCircle2,
  Lock,
  ChevronDown,
  CloudOff,
  X,
} from "lucide-react";
import { cn } from "@/ui/utils";

export default function StoreReportPage() {
  const { session } = useAuth();
  const queryClient = useQueryClient();

  const [selectedPeriod, setSelectedPeriod] = useState<string>(() => session?.period || new Date().toISOString().slice(0, 7));
  // The day being filled in (YYYY-MM-DD); null until the month's days have loaded. The month as a
  // whole is not shown here: it is a reviewer's read-only view.
  const [view, setView] = useState<string | null>(null);
  const isDayView = view !== null;
  // Local drafts are kept per day, so one day never overwrites another.
  const draftKey = `${selectedPeriod}:${view ?? ""}`;

  useEffect(() => {
    document.title = `${session?.organisation?.name || uk.nav.report} — ${uk.appTitle}`;
  }, [session?.organisation?.name]);

  // Map of `${productId}_${priceCents}` -> quantity
  const [quantities, setQuantities] = useState<Record<string, number>>({});
  const [initialSnapshot, setInitialSnapshot] = useState<string>("");
  const [feedback, setFeedback] = useState<{ type: "ok" | "err"; message: string; reload?: boolean } | null>(null);
  // Keep the old quantities for comparison, never as a replacement for a newer revision.
  const [staleDraft, setStaleDraft] = useState<Record<string, number> | null>(null);
  const [isSubmitConfirmOpen, setIsSubmitConfirmOpen] = useState(false);
  const [isOffline, setIsOffline] = useState(!navigator.onLine);

  // Read by the 'online' listener (registered once): whether unsaved numbers are waiting on this device.
  const dirtyRef = useRef(false);
  useEffect(() => {
    const handleOnline = () => {
      setIsOffline(false);
      // Nothing is sent by itself: remind the employee to save what was typed offline.
      if (dirtyRef.current) setFeedback({ type: "err", message: uk.store.backOnlineUnsaved });
    };
    const handleOffline = () => setIsOffline(true);
    window.addEventListener("online", handleOnline);
    window.addEventListener("offline", handleOffline);
    return () => {
      window.removeEventListener("online", handleOnline);
      window.removeEventListener("offline", handleOffline);
    };
  }, []);

  // The month's days and the months the store can open.
  // Re-read every minute and on focus: a tab left open overnight learns the new "today" (and the new month).
  const daysQuery = useQuery<MonthDaysDTO>({
    queryKey: ["storeDays", selectedPeriod],
    queryFn: () => reportsApi.storeDays(selectedPeriod),
    staleTime: 60 * 1000,
    refetchInterval: 60 * 1000,
    refetchOnWindowFocus: true,
  });
  const days = daysQuery.data;
  // The current month comes from the server's today first (it follows midnight), then the session.
  const currentMonth = days?.today?.slice(0, 7) ?? session?.period ?? new Date().toISOString().slice(0, 7);

  // Open today (or the month's last day with entries) when a month is chosen.
  useEffect(() => {
    if (view === null && days && days.period === selectedPeriod) setView(defaultView(days));
  }, [days, view, selectedPeriod]);

  // The selected day's form.
  const dayQuery = useQuery<DayReportDTO>({
    queryKey: ["storeDay", selectedPeriod, view],
    queryFn: () => reportsApi.storeDay(selectedPeriod, view ?? ""),
    enabled: isDayView,
    staleTime: 60 * 1000,
    // A day locked at midnight shows as read-only when the employee comes back to the tab.
    refetchOnWindowFocus: true,
  });
  const report = isDayView ? dayQuery.data : undefined;
  const active = isDayView ? dayQuery : daysQuery;
  const { isLoading, isError, error, refetch } = active;

  // Clear feedback when switching months or days
  useEffect(() => {
    setFeedback(null);
    setStaleDraft(null);
  }, [selectedPeriod, view]);

  // Initialize quantities when report data loads
  useEffect(() => {
    if (!report) return;

    const serverMap: Record<string, number> = {};
    for (const row of report.rows || []) {
      for (const input of row.inputs || []) {
        const inputKey = `${row.id}_${input.price_cents}`;
        serverMap[inputKey] = input.quantity;
        serverMap[`${inputKey}_calc`] = input.quantity_calc ?? 0;
      }
    }

    // Unsaved changes on this device come back, but only if nobody saved the day since they were made: restoring
    // them over a colleague's newer save would overwrite (or double) the colleague's numbers. The baseline stays the
    // server's numbers, so restored changes show as unsaved (and guard the tab) until they are saved.
    let restored = serverMap;
    const localDraft = loadLocalDraft(draftKey, session?.organisation?.id ?? undefined);
    if (localDraft && !report.read_only) {
      if ((localDraft.revision ?? 0) === report.revision) {
        restored = { ...serverMap, ...localDraft.quantities };
      } else {
        setStaleDraft(localDraft.quantities);
      }
    }

    setQuantities(restored);
    setInitialSnapshot(JSON.stringify(serverMap));
  }, [report, draftKey, session?.organisation?.id]);

  // Compute dirty state
  const isDirty = useMemo(() => {
    if (!report || report.read_only) return false;
    return JSON.stringify(quantities) !== initialSnapshot;
  }, [quantities, initialSnapshot, report]);
  dirtyRef.current = isDirty;

  // Navigation guard against accidental tab closure when dirty
  useEffect(() => {
    const handleBeforeUnload = (e: BeforeUnloadEvent) => {
      if (isDirty) {
        e.preventDefault();
        e.returnValue = uk.store.unsavedBeforeUnload;
      }
    };
    window.addEventListener("beforeunload", handleBeforeUnload);
    return () => window.removeEventListener("beforeunload", handleBeforeUnload);
  }, [isDirty]);

  // Handle quantity changes
  const handleQuantityChange = useCallback(
    (productId: number, priceCents: number, newQty: number, calculation = false) => {
      setFeedback((current) => current?.type === "ok" ? null : current);
      setQuantities((prev) => {
        const quantityKey = `${productId}_${priceCents}${calculation ? "_calc" : ""}`;
        const next = { ...prev, [quantityKey]: newQty };
        // Persist locally for offline draft protection
        saveLocalDraft(draftKey, next, session?.organisation?.id ?? undefined, report?.revision);
        return next;
      });
    },
    [draftKey, session?.organisation?.id, report?.revision]
  );

  // The typed quantity of a product at a price, or the saved one.
  const qtyOf = (productId: number, input: { price_cents: number; quantity: number }) => quantities[`${productId}_${input.price_cents}`] ?? input.quantity;

  // The day's live total, the products no longer sold included.
  const overallTotalCents = useMemo(() => {
    if (!report) return 0;
    let total = report.inactive_total_cents || 0;
    for (const row of report.rows || []) {
      for (const input of row.inputs || []) total += Math.max(0, quantities[`${row.id}_${input.price_cents}`] ?? input.quantity) * input.price_cents;
    }
    return total;
  }, [report, quantities]);

  // Mutation to save draft or submit
  const saveMutation = useMutation({
    mutationFn: async (action: "draft" | "submit") => {
      if (!report) throw new Error("No report loaded");

      const items: ReportSaveDTO["quantities"] = [];
      for (const row of report.rows || []) {
        for (const input of row.inputs || []) {
          items.push({
            product_id: row.id,
            price_cents: input.price_cents,
            quantity: Math.max(0, qtyOf(row.id, input)),
            quantity_calc: Math.max(
              0,
              quantities[`${row.id}_${input.price_cents}_calc`] ?? input.quantity_calc ?? 0
            ),
          });
        }
      }

      const payload: ReportSaveDTO = {
        action,
        quantities: items,
        // The day as this employee loaded it: a colleague's newer save makes the server refuse instead of overwrite.
        revision: report.revision,
      };

      return await reportsApi.saveStoreDay(selectedPeriod, view ?? "", payload);
    },
    onSuccess: (updatedDay, action) => {
      queryClient.setQueryData(["storeDay", selectedPeriod, view], updatedDay);
      queryClient.invalidateQueries({ queryKey: ["storeDays", selectedPeriod] });
      setInitialSnapshot(JSON.stringify(quantities));
      setStaleDraft(null);
      clearLocalDraft(draftKey, session?.organisation?.id ?? undefined);

      setFeedback({
        type: "ok",
        message: action === "submit" ? uk.daily.daySubmitted : uk.daily.daySaved,
      });
      if (action === "submit") setIsSubmitConfirmOpen(false);
    },
    onError: (err) => {
      setIsSubmitConfirmOpen(false);
      setFeedback({
        type: "err",
        // The API client turns network failures and server errors into Ukrainian ApiErrors; anything else is ours.
        message: err instanceof ApiError ? err.message : uk.store.saveError,
        // A colleague changed the day meanwhile (409 with the revision check): offer to load their version.
        reload: err instanceof ApiError && err.status === 409,
      });
    },
  });

  // Period navigation
  const periods = useMemo(() => daysQuery.data?.available_periods || [], [daysQuery.data?.available_periods]);
  const periodIdx = periods.indexOf(selectedPeriod);

  const previousPeriod = useMemo(() => {
    if (periodIdx > 0) return periods[periodIdx - 1];
    if (periodIdx === -1) {
      const prev = periods.filter((p) => p < selectedPeriod);
      if (prev.length > 0) return prev[prev.length - 1];
      return shiftPeriod(selectedPeriod, -1);
    }
    return null;
  }, [periods, periodIdx, selectedPeriod]);

  const nextPeriod = useMemo(() => {
    if (periodIdx >= 0 && periodIdx < periods.length - 1) {
      const next = periods[periodIdx + 1];
      return next <= currentMonth ? next : null;
    }
    if (periodIdx === -1) {
      const nextList = periods.filter((p) => p > selectedPeriod && p <= currentMonth);
      if (nextList.length > 0) return nextList[0];
      const shifted = shiftPeriod(selectedPeriod, 1);
      return shifted <= currentMonth ? shifted : null;
    }
    return null;
  }, [periods, periodIdx, selectedPeriod, currentMonth]);

  const changeMonth = (period: string | null) => {
    if (!period) return;
    setSelectedPeriod(period);
    setView(null);
  };

  // When midnight passes while the tab is open on today, follow it to the new day (or month). A day picked on purpose,
  // or one with unsaved numbers, is left alone.
  // A pending save and its feedback belong to the day that initiated it. Hold that day
  // through confirmation and the server response, including across midnight.
  const holdDay = saveMutation.isPending || isSubmitConfirmOpen;
  // A notification («День відкрито для змін») names the day: open it, then drop the address so that the page is free again.
  const [searchParams, setSearchParams] = useSearchParams();
  const linkedDay = searchParams.get("day");
  useEffect(() => {
    if (!linkedDay || holdDay) return;
    if (/^\d{4}-(0[1-9]|1[0-2])-\d{2}$/.test(linkedDay)) {
      setSelectedPeriod(linkedDay.slice(0, 7));
      setView(linkedDay);
    }
    setSearchParams({}, { replace: true });
  }, [linkedDay, holdDay, setSearchParams]);

  const lastToday = useRef<string | undefined>(undefined);
  useEffect(() => {
    const now = days?.today;
    if (!now) return;
    const prev = lastToday.current;
    lastToday.current = now;
    if (!prev || prev === now || view !== prev || isDirty || holdDay) return;
    if (now.slice(0, 7) !== selectedPeriod) {
      setSelectedPeriod(now.slice(0, 7));
      setView(null);
    } else {
      setView(now);
    }
  }, [days?.today, view, isDirty, holdDay, selectedPeriod]);

  const priceTags: Record<string, string> = { old: uk.store.priceOldTag, new: uk.store.priceNewTag, saved: uk.store.priceSavedTag };

  const rows = report?.rows || [];
  const inactiveRows = report?.inactive_rows || [];
  const filled = rows.filter((row) => (row.inputs || []).some((input) => qtyOf(row.id, input) > 0)).length;
  const locked = Boolean(report?.read_only) || saveMutation.isPending;
  const storeName = session?.organisation?.name || session?.login;
  const dayTitle = view ? formatDayReadable(view) : "";
  // Every day is a working day: an empty day cannot be submitted (the server refuses it too).
  const hasQuantity = Object.values(quantities).some((q) => q > 0);
  const monthLocked = Boolean(report?.read_only && report.status !== "submitted" && !report.closed);
  // Why the day is read-only (the most specific reason first).
  const lockedNotice = !report?.read_only
    ? ""
    : report.closed
      ? uk.daily.storeClosed
      : report.missed && !report.submission
        ? uk.daily.storeMissed
        : monthLocked
          ? uk.daily.monthLocked
          : report.auto_locked_at && !report.submission
            ? uk.daily.storeAutoLocked
            : uk.daily.dayReadOnly;
  // An open day: until midnight; a day a reviewer reopened: until the next midnight.
  const openNotice = report && !report.read_only
    ? view === days?.today ? uk.daily.openUntilMidnight : uk.daily.reopenedUntilMidnight
    : "";
  const daysSent = days ? days.days.filter((d) => d.status === "submitted").length : 0;

  return (
    // Rendered inside the shell (sidebar on wide screens, bottom navigation on phones), like every other page.
    <div className="mx-auto w-full max-w-3xl max-sm:flex max-sm:min-h-[calc(var(--app-height)-var(--bottom-nav-height)-60px-1.25rem)] max-sm:flex-col">
      <div className="space-y-3 max-sm:flex-1 sm:space-y-5">
        <div className="flex items-end justify-between gap-2 sm:gap-4">
          <div className="min-w-0">
            <p className="text-sm font-semibold text-primary">
              {storeName ? `${storeName} · ` : ""}
              {uk.store.monthLabel}
            </p>
            <h1 className="text-[clamp(1.25rem,6.5vw,1.875rem)] leading-tight sm:text-[2.25rem]">{formatPeriodReadable(selectedPeriod)}</h1>
            {days && days.days.length > 0 && (
              <p className="mt-1 text-sm text-text-muted">{uk.daily.daysSubmittedOf(daysSent, days.days.length)}</p>
            )}
          </div>
          <div className="flex shrink-0 items-center gap-1.5">
            <Button variant="outline" size="icon" onClick={() => changeMonth(previousPeriod)} disabled={holdDay || !previousPeriod} aria-label={uk.store.previousMonth}>
              <ChevronLeft className="h-5 w-5" aria-hidden="true" />
            </Button>
            <Button variant="outline" size="icon" onClick={() => changeMonth(nextPeriod)} disabled={holdDay || !nextPeriod} aria-label={uk.store.nextMonth}>
              <ChevronRight className="h-5 w-5" aria-hidden="true" />
            </Button>
          </div>
        </div>

        {days && view && <DayStrip days={days} value={view} onChange={setView} disabled={holdDay} />}

        {view && (
          <div className="space-y-1">
            <h2 className="text-xl leading-tight">{dayTitle}</h2>
            {isDayView && report && (
              <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-sm text-text-muted">
                {report.missed ? <MissedBadge late={Boolean(report.submission)} /> : <StatusPill status={report.status} />}
                <span>{uk.store.filledOf(filled, rows.length)}</span>
                <Signature status={report.status} signed={report} />
                {report.saved && <span>{uk.daily.lastSaved(report.saved.by, formatDateTime(report.saved.signed_at))}</span>}
              </div>
            )}
          </div>
        )}

        {isOffline && (
          <p className="flex items-center gap-2 border-l-2 border-attention bg-attention-soft px-3 py-2 text-sm text-attention">
            <CloudOff className="h-4 w-4 shrink-0" aria-hidden="true" />
            {uk.store.offlineNotice}
          </p>
        )}

        {staleDraft && (
          <p role="status" className="flex items-start gap-2 border-l-2 border-attention bg-attention-soft px-3 py-2 text-sm text-attention">
            <AlertCircle className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
            <span className="flex-1">{uk.daily.staleDraft}</span>
            <button type="button" onClick={() => setStaleDraft(null)} aria-label={uk.common.close} className="grid min-h-touch min-w-touch shrink-0 place-items-center rounded-control opacity-70 transition-opacity hover:opacity-100 focus-visible:opacity-100 focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-primary">
              <X className="h-4 w-4" aria-hidden="true" />
            </button>
          </p>
        )}

        {lockedNotice && (
          <p
            className={cn(
              "flex items-center gap-2 border-l-2 px-3 py-2 text-sm",
              report?.missed || report?.closed ? "border-destructive bg-destructive/10 text-destructive" : "border-primary bg-primary-soft text-primary",
            )}
          >
            <Lock className="h-4 w-4 shrink-0" aria-hidden="true" />
            {lockedNotice}
          </p>
        )}
        {openNotice && <p className="text-sm text-text-muted">{openNotice}</p>}

        {isLoading && <SkeletonRows rows={5} />}

        {isError && (
          <div role="alert" className="ledger space-y-3 py-6">
            <p className="text-sm text-destructive">{error instanceof Error ? error.message : uk.store.loadError}</p>
            <Button variant="outline" size="sm" onClick={() => refetch()}>
              {uk.store.retry}
            </Button>
          </div>
        )}

        {report && (
          <section aria-label={uk.store.productsLabel}>
            <ul className="divide-y divide-border rounded-card border border-border bg-surface px-3 shadow-card sm:px-5">
              {rows.map((row: ReportLineDTO) => {
                const inputs = row.inputs || [];
                const multi = inputs.length > 1;
                return (
                  <li key={row.id} className="py-2.5 sm:py-3">
                    {multi && <p className="pb-1 font-medium text-text-main">{row.name}</p>}
                    <div className={cn(multi && "space-y-2 border-l-2 border-border pl-3")}>
                      {inputs.map((input) => {
                        const key = `${row.id}_${input.price_cents}`;
                        const qty = qtyOf(row.id, input);
                        const previous = staleDraft?.[key];
                        const previousCalc = staleDraft?.[`${key}_calc`];
                        const lineSum = Math.max(0, qty) * input.price_cents;
                        const tag = priceTags[input.label] ?? "";
                        const unit = input.free_price ? uk.store.freeAmount : formatCurrency(input.price_cents);
                        const label = `${row.name}, ${unit}`;
                        return (
                          <div key={key} className="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-3 gap-y-1.5 wrap-anywhere sm:grid-cols-[minmax(0,1fr)_auto_8.5rem]">
                            <div className="min-w-0">
                              {!multi && <p className="font-medium text-text-main">{row.name}</p>}
                              <p className="figure text-sm text-text-muted">
                                {unit}
                                {tag && <span className="ml-2 font-sans text-xs text-attention">{tag}</span>}
                              </p>
                              {Number.isSafeInteger(previous) && previous !== input.quantity && (
                                <p className="text-sm text-attention">{uk.daily.localQuantity}: {previous}</p>
                              )}
                              {report.calculation_enabled && Number.isSafeInteger(previousCalc) && previousCalc !== (input.quantity_calc ?? 0) && (
                                <p className="text-sm text-attention">{uk.daily.localCalculation}: {previousCalc}</p>
                              )}
                              {lineSum > 0 && <p className="figure text-sm text-text-main sm:hidden">= {formatCurrency(lineSum)}</p>}
                            </div>
                            <div className="contents sm:flex sm:flex-col sm:items-end sm:gap-1.5">
                              <QuantityStepper value={qty} disabled={locked} label={label} onChange={(val) => handleQuantityChange(row.id, input.price_cents, val)} />
                              {report.calculation_enabled && (
                                <div className="contents sm:flex sm:items-center sm:gap-2">
                                  <span className="text-xs text-text-muted">{uk.store.calculationShort}</span>
                                  <QuantityStepper
                                    value={quantities[`${key}_calc`] ?? input.quantity_calc ?? 0}
                                    disabled={locked}
                                    label={`${uk.store.calculationQuantity}: ${label}`}
                                    onChange={(val) => handleQuantityChange(row.id, input.price_cents, val, true)}
                                  />
                                </div>
                              )}
                            </div>
                            <p className={cn("figure hidden text-right text-[1.0625rem] sm:block", lineSum > 0 ? "text-text-main" : "text-text-muted/50")}>
                              {formatCurrency(lineSum)}
                            </p>
                          </div>
                        );
                      })}
                    </div>
                  </li>
                );
              })}
            </ul>

            {inactiveRows.length > 0 && (
              <details className="group border-t border-border">
                <summary className="flex min-h-[52px] cursor-pointer list-none items-center justify-between gap-3 py-2 [&::-webkit-details-marker]:hidden">
                  <span className="text-sm font-medium text-text-muted">
                    {uk.store.inactiveSectionTitle} ({inactiveRows.length})
                  </span>
                  <span className="flex items-center gap-3">
                    {report.inactive_total_cents > 0 && <span className="figure text-sm text-text-main">{formatCurrency(report.inactive_total_cents)}</span>}
                    <ChevronDown className="h-4 w-4 text-text-muted transition-transform group-open:rotate-180" aria-hidden="true" />
                  </span>
                </summary>
                <p className="pb-2 text-xs text-text-muted">{uk.store.inactiveHelp}</p>
                <ul className="divide-y divide-border border-l-2 border-border pl-3 text-sm">
                  {inactiveRows.map((inRow, idx) => (
                    <li key={idx} className="flex items-center justify-between gap-3 py-2">
                      <span className="min-w-0">
                        <span className="block text-text-main">{inRow.name}</span>
                        <span className="figure block text-xs text-text-muted">{inRow.lines}</span>
                      </span>
                      <span className="figure text-text-main">{formatCurrency(inRow.sum_cents)}</span>
                    </li>
                  ))}
                </ul>
              </details>
            )}
          </section>
        )}
      </div>

      {/* The day's total and the two actions stay in reach while the list scrolls, above the phone navigation. */}
      <footer className="report-actions sticky bottom-(--bottom-nav-height) z-30 -mx-4 mt-6 border-t border-border bg-surface shadow-[0_-4px_16px_rgba(15,41,67,0.06)] sm:mx-0 sm:rounded-card sm:border lg:bottom-0">
        <AnimatedCollapse open={Boolean(feedback)}>
          {feedback && (
            <div
              role={feedback.type === "ok" ? "status" : "alert"}
              className={cn(
                "flex max-h-[30dvh] flex-wrap items-center gap-x-2.5 overflow-auto border-l-2 px-3 py-1 text-sm",
                feedback.type === "ok" ? "border-primary bg-primary-soft text-primary" : "border-destructive bg-destructive/10 text-destructive",
              )}
            >
              {feedback.type === "ok" ? <CheckCircle2 className="h-4 w-4 shrink-0" aria-hidden="true" /> : <AlertCircle className="h-4 w-4 shrink-0" aria-hidden="true" />}
              <span className="min-w-[min(100%,12rem)] flex-1 py-1.5">{feedback.message}</span>
              {feedback.reload && (
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() => {
                    setFeedback(null);
                    queryClient.invalidateQueries({ queryKey: ["storeDay", selectedPeriod, view] });
                    queryClient.invalidateQueries({ queryKey: ["storeDays", selectedPeriod] });
                  }}
                >
                  {uk.daily.reload}
                </Button>
              )}
              <button
                type="button"
                onClick={() => setFeedback(null)}
                aria-label={uk.common.close}
                className="grid min-h-touch min-w-touch shrink-0 place-items-center rounded-control opacity-70 transition-opacity hover:opacity-100 focus-visible:opacity-100 focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-primary"
              >
                <X className="h-4 w-4" aria-hidden="true" />
              </button>
            </div>
          )}
        </AnimatedCollapse>
        <div className="flex flex-col gap-2 px-4 py-3 sm:flex-row sm:items-center sm:justify-between sm:gap-4 sm:px-5">
          <div className="flex min-w-0 flex-wrap items-center justify-between gap-x-2 sm:block">
            <span className="block text-sm font-medium text-text-muted">
              {uk.daily.dayTotal}
              {isOffline && <span className="ml-2 font-medium text-attention">{uk.store.offline}</span>}
              {isDirty && (
                <span role="status" className="ml-2 font-medium text-attention">
                  {uk.store.unsavedChanges}
                </span>
              )}
              {!isDirty && report?.saved && <span className="ml-2 font-normal">{uk.daily.savedAt(formatDateTime(report.saved.signed_at))}</span>}
            </span>
            <span className="figure block text-[1.375rem] font-bold leading-tight text-primary">
              {formatCurrency(overallTotalCents)}
            </span>
            {report && !report.read_only && !hasQuantity && (
              <span id="empty-day-hint" className="block text-xs text-text-muted">
                {uk.daily.emptyDayHint}
              </span>
            )}
          </div>

          {!isDayView ? null : !report?.read_only ? (
            <div className="grid grid-cols-2 gap-2 sm:flex sm:items-center">
              <Button
                variant="outline"
                onClick={() => saveMutation.mutate("draft")}
                disabled={isOffline || saveMutation.isPending || !report}
                isLoading={saveMutation.isPending && saveMutation.variables === "draft"}
                className="px-1.5 max-[359px]:text-[0.8125rem] sm:px-3"
              >
                {saveMutation.isPending && saveMutation.variables === "draft" ? uk.store.savingDraft : uk.store.saveDraft}
              </Button>
              <Button
                onClick={() => setIsSubmitConfirmOpen(true)}
                disabled={isOffline || saveMutation.isPending || !report || !hasQuantity}
                aria-describedby={!hasQuantity ? "empty-day-hint" : undefined}
                className="px-1.5 max-[359px]:text-[0.8125rem] sm:px-3"
              >
                {uk.daily.submitDay}
              </Button>
            </div>
          ) : (
            <span className="flex items-center gap-1.5 text-sm font-medium text-primary">
              <Lock className="h-4 w-4" aria-hidden="true" />
              {report?.status === "submitted" ? uk.store.statusSent : uk.store.statusNew}
            </span>
          )}
        </div>
      </footer>

      <Dialog open={isSubmitConfirmOpen} onOpenChange={setIsSubmitConfirmOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{uk.daily.confirmSubmitTitle}</DialogTitle>
            <DialogDescription>{uk.daily.confirmSubmitMessage}</DialogDescription>
          </DialogHeader>
          <dl className="ledger total-row grid grid-cols-[1fr_auto] gap-x-4 gap-y-1.5 py-3 text-sm">
            <dt className="text-text-muted">{uk.daily.dayLabel}</dt>
            <dd className="text-right font-medium text-text-main">{dayTitle}</dd>
            <dt className="text-text-muted">{uk.daily.dayTotal}</dt>
            <dd className="figure text-right text-base font-semibold text-text-main">{formatCurrency(overallTotalCents)}</dd>
          </dl>
          {isOffline && <p role="alert" className="text-sm text-attention">{uk.store.offlineNotice}</p>}
          <DialogFooter>
            <Button variant="ghost" onClick={() => setIsSubmitConfirmOpen(false)} disabled={saveMutation.isPending}>
              {uk.store.cancelButton}
            </Button>
            <Button
              onClick={() => saveMutation.mutate("submit")}
              isLoading={saveMutation.isPending && saveMutation.variables === "submit"}
              disabled={isOffline || saveMutation.isPending}
            >
              {uk.store.confirmSubmitButton}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}

