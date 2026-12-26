/**
 * «Звіти» for one month: every store's report state (the register) and the products matrix that
 * the Excel export mirrors. Replaces the former separate summary and reports-list pages.
 */

import { ViewTabs } from "@/ui/ViewTabs";
import { useToday } from "@/platform/businessDay";
import { SkeletonRows } from "@/ui/Skeleton";
import { Fragment } from "react";
import { Link, useLocation, useSearchParams } from "react-router-dom";
import { useQuery } from "@tanstack/react-query";
import { ChevronLeft, ChevronRight, Download, Store } from "lucide-react";
import { reportsApi } from "@/modules/reports/api";
import { uk, formatCurrency, formatPeriodReadable, formatDayReadable, formatDayShort } from "@/modules/reports/i18n";
import { StatusPill } from "@/modules/reports/components/StatusPill";
import { signatureLines } from "@/modules/reports/components/Signature";
import { MissedBadge } from "@/modules/reports/components/MissedBadge";
import type { AdminReportListItemDTO, DailyReportListItemDTO, MissedStoreDTO, SummaryDTO, SummaryRowDTO } from "@/platform/api/types";
import { daysBetween } from "@/modules/reports/components/DayStrip";
import { buttonClass, Button } from "@/ui/Button";
import { LedgerSection } from "@/ui/LedgerSection";
import { PageHeader } from "@/ui/PageHeader";
import { PeriodPicker } from "@/ui/PeriodPicker";
import { Switch } from "@/ui/Switch";
import { Select } from "@/ui/Select";
import { cn } from "@/ui/utils";

const m = uk.month;

export default function ReportsMonthPage() {
  const [searchParams, setSearchParams] = useSearchParams();
  const today = useToday();
  const requested = searchParams.get("period");
  const period = requested && /^\d{4}-(0[1-9]|1[0-2])$/.test(requested) ? requested : today.slice(0, 7);
  const submittedOnly = ["1", "true"].includes(searchParams.get("submitted_only") ?? "");
  // Two tabs: «За день» (the default; ?day=YYYY-MM-DD, today or the month's last day) and «За місяць» (?tab=month,
  // the read-only sum of the days).
  const tab: "day" | "month" = searchParams.get("tab") === "month" ? "month" : "day";
  const monthDays = daysBetween(`${period}-01`, lastDayOf(period) < today ? lastDayOf(period) : today);
  const requestedDay = searchParams.get("day") ?? "";
  const pickedDay = monthDays.includes(requestedDay) ? requestedDay : monthDays[monthDays.length - 1] ?? "";
  const day = tab === "day" ? pickedDay : "";

  const reportsQuery = useQuery({ queryKey: ["adminReports", period], queryFn: () => reportsApi.reportList(period), enabled: !day });
  const dailyQuery = useQuery({ queryKey: ["adminDailyReports", day], queryFn: () => reportsApi.dailyReports(day), enabled: Boolean(day) });
  const missedQuery = useQuery({ queryKey: ["adminMissedDays", period], queryFn: () => reportsApi.missedDays(period) });
  const summaryQuery = useQuery({
    queryKey: ["adminSummary", period, submittedOnly, day],
    queryFn: () => reportsApi.summary({ period, submitted_only: submittedOnly, day: day || undefined }),
  });

  const update = (change: (next: URLSearchParams) => void) => {
    const next = new URLSearchParams(searchParams);
    change(next);
    setSearchParams(next);
  };

  const openDay = (d: string) => update((n) => n.set("day", d));
  const dayIndex = monthDays.indexOf(day);
  const missingOnly = searchParams.get("missing") === "1";

  const registerQuery = day ? dailyQuery : reportsQuery;
  const reports: RegisterItem[] = (day ? dailyQuery.data : reportsQuery.data) ?? [];
  const sent = reports.filter((r) => r.status === "submitted").length;
  const unreported = reports.filter((r) => (day ? r.status === "none" : !r.report_id));
  const missing = unreported.length;

  return (
    <div className="mx-auto max-w-[1180px] space-y-4 lg:space-y-6">
      <PageHeader
        className="flex-row items-center justify-between gap-2 pb-0 md:items-center"
        crumb={m.crumb}
        title={day ? formatDayReadable(day) : formatPeriodReadable(period)}
        actions={
          <a
            href={reportsApi.summaryExcelUrl(period, submittedOnly, day || undefined)}
            download
            title={uk.summary.downloadXlsx}
            aria-label={uk.summary.downloadXlsx}
            className={cn(buttonClass("primary"), "min-w-touch max-sm:px-3")}
          >
            <Download className="h-[18px] w-[18px]" aria-hidden="true" />
            <span className="hidden sm:inline">{uk.summary.downloadXlsx}</span>
          </a>
        }
      />
      <div className="flex flex-wrap items-center gap-2 sm:gap-3">
        <ViewTabs
          idPrefix="reports"
          panelId="reports-panel"
          label={uk.daily.tabsLabel}
          tabs={[
            { id: "day", label: uk.daily.tabDay },
            { id: "month", label: uk.daily.tabMonth },
          ]}
          active={tab}
          onChange={(next) =>
            update((n) => {
              if (next === "month") n.set("tab", "month");
              else n.delete("tab");
            })
          }
        />
        <PeriodPicker
          value={period}
          onChange={(p) =>
            update((n) => {
              n.set("period", p);
              n.delete("day");
            })
          }
          labels={{ previous: uk.store.previousMonth, next: uk.store.nextMonth, month: uk.store.monthLabel }}
        />
        {tab === "day" && monthDays.length > 0 && (
          <div className="flex min-w-0 flex-auto items-center gap-2 sm:flex-initial">
            <Button variant="outline" size="icon" className="shrink-0" onClick={() => openDay(monthDays[dayIndex - 1])} disabled={dayIndex <= 0} aria-label={uk.daily.previousDay}>
              <ChevronLeft className="h-5 w-5" aria-hidden="true" />
            </Button>
            <Select
              value={day}
              onChange={(e) => openDay(e.target.value)}
              aria-label={uk.daily.pickDay}
              className="w-auto min-w-0 flex-auto font-medium sm:min-w-44 sm:flex-initial"
            >
              {[...monthDays].reverse().map((d) => (
                <option key={d} value={d}>
                  {formatDayShort(d)}
                  {d === today ? ` · ${uk.daily.today}` : ""}
                </option>
              ))}
            </Select>
            <Button variant="outline" size="icon" className="shrink-0" onClick={() => openDay(monthDays[dayIndex + 1])} disabled={dayIndex >= monthDays.length - 1} aria-label={uk.daily.nextDay}>
              <ChevronRight className="h-5 w-5" aria-hidden="true" />
            </Button>
          </div>
        )}
      </div>

      <div role="tabpanel" id="reports-panel" aria-labelledby={`reports-tab-${tab}`} className="space-y-4 sm:space-y-5">
        {tab === "month" && <p className="text-sm text-text-muted">{uk.daily.monthTabNote}</p>}

        {missedQuery.error ? (
          <LedgerSection id="missed" title={uk.daily.missedTitle}>
            <QueryState query={missedQuery} />
          </LedgerSection>
        ) : (missedQuery.data ?? []).length > 0 && (
          <LedgerSection id="missed" title={uk.daily.missedTitle} description={uk.daily.missedDescription}>
            <MissedList stores={missedQuery.data ?? []} />
          </LedgerSection>
        )}

        <LedgerSection
          id="stores"
          title={m.storesTitle}
          description={registerQuery.data && (reports.length ? `${m.submittedOf(sent, reports.length)}, ${m.notReported(missing)}` : m.noDivisions)}
          actions={reports.length > 0 && (
            <div className="flex flex-wrap items-center gap-3">
              {(missing > 0 || missingOnly) && (
                <Switch
                  checked={missingOnly}
                  onChange={(checked) => update((n) => (checked ? n.set("missing", "1") : n.delete("missing")))}
                  label={uk.daily.notReportedOnly}
                  onText={uk.daily.notReportedOnly}
                  offText={uk.daily.allStores}
                />
              )}
              <progress
                value={sent}
                max={reports.length}
                aria-label={m.submittedOf(sent, reports.length)}
                className="hidden h-2 w-28 overflow-hidden sm:block rounded-full bg-surface-raised accent-primary [&::-webkit-progress-bar]:bg-surface-raised [&::-webkit-progress-value]:bg-primary"
              />
              <span aria-hidden="true" className="figure hidden text-sm font-bold text-primary sm:inline">{Math.round((sent / reports.length) * 100)}%</span>
            </div>
          )}
        >
          <StoreRegister query={registerQuery} reports={missingOnly ? unreported : reports} day={day} emptyText={missingOnly && reports.length > 0 ? m.notReported(0) : uk.reports.noReports} />
        </LedgerSection>

        <LedgerSection
          id="products"
          title={day ? uk.daily.dayProductsTitle : m.productsTitle}
          description={day ? undefined : m.productsDescription}
          actions={
            <Switch
              checked={submittedOnly}
              onChange={(checked) => update((n) => (checked ? n.set("submitted_only", "1") : n.delete("submitted_only")))}
              label={uk.summary.submittedOnly}
              onText={uk.summary.submittedOnly}
              offText={m.allReports}
            />
          }
        >
          <ProductsMatrix query={summaryQuery} />
        </LedgerSection>
      </div>
    </div>
  );
}

/** Who did not submit which days of the month before midnight; each date opens that day of the store's report. */
function MissedList({ stores }: { stores: MissedStoreDTO[] }) {
  const { search } = useLocation();
  return (
    <ul className="divide-y divide-border">
      {stores.map((s) => (
        <li key={s.store_id} className="flex flex-wrap items-baseline gap-x-4 gap-y-2 px-1 py-3">
          <span className="min-w-40 flex-1">
            <span className="block font-medium text-text-main">{s.store_name}</span>
            <span className="block text-sm text-destructive">{uk.daily.missedDays(s.days.length)}</span>
          </span>
          <span className="flex flex-wrap gap-1.5">
            {s.days.map((d) => {
              const late = s.late.includes(d);
              return (
                <Link
                  key={d}
                  state={{ reviewSearch: search }}
                  to={`/admin/reports/${s.report_id}?day=${d}`}
                  aria-label={`${s.store_name}, ${formatDayReadable(d)}: ${late ? uk.daily.missedLate : uk.daily.missed}`}
                  className="inline-flex min-h-touch items-center gap-1 rounded-control border border-destructive/40 px-2.5 text-sm text-text-main transition-colors hover:bg-destructive/10 focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-primary"
                >
                  <span className="figure">{formatDayShort(d)}</span>
                  {late && <span className="text-xs text-text-muted">· {uk.daily.lateMark}</span>}
                </Link>
              );
            })}
          </span>
        </li>
      ))}
    </ul>
  );
}

type ReportQuery = { isLoading: boolean; error: unknown; refetch: () => unknown };

function QueryState({ query }: { query: ReportQuery }) {
  const { isLoading, error } = query;
  if (isLoading) return <SkeletonRows rows={4} className="mt-1" />;
  if (!error) return null;
  return (
    <div role="alert" className="flex flex-wrap items-center justify-between gap-3 py-4 text-sm text-destructive">
      <span>{error instanceof Error ? error.message : m.loadError}</span>
      <Button variant="outline" size="sm" onClick={() => query.refetch()}>
        {m.retry}
      </Button>
    </div>
  );
}

/** A store's line in the register: the month's report, or one day of it. */
type RegisterItem = AdminReportListItemDTO | DailyReportListItemDTO;

function lastDayOf(period: string): string {
  const [y, mo] = period.split("-").map(Number);
  const d = new Date(Date.UTC(y, mo, 0));
  return `${period}-${String(d.getUTCDate()).padStart(2, "0")}`;
}

function StoreRegister({
  query,
  reports,
  day,
  emptyText,
}: {
  query: ReportQuery;
  reports: RegisterItem[];
  day: string;
  emptyText: string;
}) {
  const { search } = useLocation();
  if (query.isLoading || query.error) {
    return <QueryState query={query} />;
  }
  if (reports.length === 0) return <p className="py-8 text-sm text-text-muted">{emptyText}</p>;
  const total = reports.reduce((acc, r) => acc + (r.total_cents || 0), 0);
  // With a day, a store whose month exists but that day is empty is still not reported; its link opens the day.
  const reported = (item: RegisterItem) => (day ? item.status !== "none" : Boolean(item.report_id));
  const linkOf = (item: RegisterItem) => `/admin/reports/${item.report_id}${day ? `?day=${day}` : ""}`;

  return (
    <div>
      <ul className="divide-y divide-border">
        {reports.map((item) => {
          const row = (
            <>
              <span className="col-span-2 flex min-w-0 items-center gap-3 wrap-anywhere sm:col-span-1">
                <span className="hidden h-10 w-10 shrink-0 place-items-center rounded-control bg-surface-raised text-text-muted sm:grid">
                  <Store className="h-5 w-5" aria-hidden="true" />
                </span>
                <span className="min-w-0">
                  <span className="block font-semibold text-text-main">{item.store_name}</span>
                  <span className="block text-xs text-text-muted">
                    {[
                      reported(item) && m.positions(item.item_count),
                      "days_count" in item && item.days_count && uk.daily.daysSubmittedOf(item.days_submitted ?? 0, item.days_count),
                      item.store_archived && m.archived,
                    ].filter(Boolean).join(", ")}
                  </span>
                  {signatureLines(item.status, item).map((line) => (
                    <span key={line} className="block text-xs text-text-muted">
                      {line}
                    </span>
                  ))}
                </span>
              </span>
              {"missed" in item && item.missed ? (
                <MissedBadge late={Boolean(item.submission)} className="whitespace-normal" />
              ) : (
                <StatusPill status={item.status} className="whitespace-normal" />
              )}
              <span className="figure text-right font-semibold text-text-main">{formatCurrency(item.total_cents)}</span>
              <span className="text-text-muted max-sm:col-start-3 max-sm:row-span-2 max-sm:row-start-1" aria-hidden="true">
                {item.report_id && <ChevronRight className="h-4 w-4" />}
              </span>
            </>
          );
          const base = "grid min-h-[60px] grid-cols-[minmax(0,1fr)_auto_1rem] items-center gap-x-2 gap-y-1.5 px-1 py-3 sm:grid-cols-[minmax(0,1fr)_8rem_minmax(8rem,max-content)_1rem] sm:gap-x-4";
          return (
            <li key={item.store_id}>
              {item.report_id ? (
                <Link to={linkOf(item)} state={{ reviewSearch: search }} className={cn(base, "transition-colors hover:bg-surface-raised")}>
                  {row}
                </Link>
              ) : (
                <div className={base}>{row}</div>
              )}
            </li>
          );
        })}
      </ul>
      <div className="-mx-3 flex items-center gap-2 rounded-b-card border-t border-border bg-primary-soft/50 px-4 py-3 sm:-mx-5 sm:gap-4 sm:px-6">
        <span className="flex-1 font-medium text-text-main">{day ? uk.daily.dayTotal : m.monthTotal}</span>
        <span className="figure text-right text-xl font-bold text-primary">{formatCurrency(total)}</span>
        <span className="w-4 shrink-0" />
      </div>
    </div>
  );
}

function ProductsMatrix({ query }: { query: ReportQuery & { data?: SummaryDTO } }) {
  if (query.isLoading || query.error || !query.data) {
    return <QueryState query={query} />;
  }
  const stores = query.data.stores ?? [];
  const rows = query.data.rows ?? [];
  const storeTotals = query.data.store_totals_cents ?? [];
  const grandTotal = query.data.grand_total_cents ?? 0;
  if (rows.length === 0) return <p className="py-8 text-sm text-text-muted">{uk.summary.noData}</p>;

  const withCalc = stores.some((s) => s.calculation_enabled);
  const totalQuantity = rows.reduce((acc, r) => acc + (r.free_price || r.unknown_unit ? 0 : r.quantity || 0), 0);
  const totalCalc = rows.reduce((acc, r) => acc + (r.free_price || r.unknown_unit ? 0 : r.calculation_quantity || 0), 0);
  const storeCalcTotals = stores.map((s, i) => (s.calculation_enabled ? rows.reduce((acc, r) => acc + (r.free_price || r.unknown_unit ? 0 : r.calculation_cells?.[i] || 0), 0) : 0));
  const dash = <span className="text-text-muted/50">—</span>;
  const th = "px-3 py-2.5 text-right align-bottom text-xs font-medium leading-snug text-text-muted";
  const td = "px-3 py-2.5 text-right figure text-text-main";

  // The phone view keeps the matrix's store columns, including the totals after filtering.
  const mobileRow = (row?: SummaryRowDTO) => (
    <details className={cn("group", !row && "total-row -mx-3 rounded-b-card border-t border-border px-3 sm:-mx-5 sm:px-5 md:hidden")}>
      <summary className="flex min-h-[56px] cursor-pointer list-none items-center gap-3 px-1 py-2.5 [&::-webkit-details-marker]:hidden">
        <span className="min-w-0 flex-1 wrap-anywhere">
          <span className="block font-medium text-text-main">{row ? row.name : uk.summary.grandTotal}</span>
          {row?.note && <span className="block text-xs text-text-muted">{row.note}</span>}
          <span className="block text-xs text-text-muted">
            {row ? (
              <span className="figure">{row.unknown_unit ? "Одиницю не звірено" : row.free_price ? uk.store.freeAmount : `${formatCurrency(row.price_cents)} × ${row.quantity}`}</span>
            ) : (
              <>{uk.store.quantity}: <span className="figure">{totalQuantity}</span></>
            )}
          </span>
          {withCalc && (
            <span className="block text-xs text-text-muted">
              {uk.store.calculationShort}: <span className="figure">{row ? row.calculation_quantity ?? 0 : totalCalc}</span>
            </span>
          )}
        </span>
        <span className={cn("figure text-right text-text-main", !row && "text-xl font-semibold")}>
          {formatCurrency(row ? row.sum_cents : grandTotal)}
        </span>
        <ChevronRight className="h-4 w-4 shrink-0 text-text-muted transition-transform group-open:rotate-90" aria-hidden="true" />
      </summary>
      <dl className="mb-3 ml-1 grid grid-cols-[minmax(0,1fr)_auto] gap-x-3 gap-y-2 border-l-2 border-border pl-3 text-sm">
        {stores.map((store, i) => (
          <Fragment key={store.id}>
            <dt className="text-text-muted wrap-anywhere">{store.name}{store.archived && `, ${m.archived}`}</dt>
            <dd className="text-right">
              <span className="figure">{row ? row.cells?.[i] ?? 0 : formatCurrency(storeTotals[i] ?? 0)}</span>
              {store.calculation_enabled && (
                <span className="block text-xs text-text-muted">
                  {uk.store.calculationShort}: <span className="figure">{row ? row.calculation_cells?.[i] ?? 0 : storeCalcTotals[i]}</span>
                </span>
              )}
            </dd>
          </Fragment>
        ))}
      </dl>
    </details>
  );

  return (
    <>
      {/* Wide screens: the full matrix, with the product column pinned while stores scroll. */}
      <div className="-mx-5 hidden max-h-[72vh] overflow-auto rounded-b-card md:block">
        <table className="w-full border-collapse text-sm">
          <thead className="sticky top-0 z-20 bg-surface-raised">
            <tr className="border-b border-border">
              <th className="sticky left-0 z-30 min-w-[220px] bg-surface-raised pl-5 pr-3 py-2.5 text-left text-xs font-medium text-text-muted">{uk.summary.tableProduct}</th>
              <th className={th}>{uk.summary.tablePrice}</th>
              {stores.map((store) => (
                <Fragment key={store.id}>
                  <th className={cn(th, "min-w-[92px] max-w-[150px]")}>
                    <span title={store.name}>{store.name}</span>
                    {store.archived && <span className="block font-normal">{m.archived}</span>}
                  </th>
                  {store.calculation_enabled && <th className={cn(th, "min-w-[120px]")}>{uk.summary.tableCalculationQuantity}</th>}
                </Fragment>
              ))}
              <th className={cn(th, "border-l border-border")}>{uk.summary.tableTotalQuantity}</th>
              {withCalc && <th className={th}>{uk.summary.tableCalculationQuantityTotal}</th>}
              <th className={cn(th, "min-w-[130px]")}>{uk.summary.tableTotalSum}</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-border">
            {rows.map((row, idx) => (
              <tr key={`${row.name}-${row.price_cents}-${idx}`} className="hover:bg-surface-raised/60">
                <td className="sticky left-0 z-10 bg-surface pl-5 pr-3 py-2.5 text-left">
                  <span className="block font-medium text-text-main">{row.name}</span>
                  {row.note && <span className="block text-xs text-text-muted">{row.note}</span>}
                </td>
                <td className={cn(td, "whitespace-nowrap text-text-muted")}>{formatCurrency(row.price_cents)}</td>
                {stores.map((store, i) => (
                  <Fragment key={store.id}>
                    <td className={td}>{row.cells?.[i] || dash}</td>
                    {store.calculation_enabled && <td className={td}>{row.calculation_cells?.[i] || dash}</td>}
                  </Fragment>
                ))}
                <td className={cn(td, "border-l border-border font-semibold")}>{row.quantity}</td>
                {withCalc && <td className={cn(td, "font-semibold")}>{row.calculation_quantity}</td>}
                <td className={cn(td, "whitespace-nowrap font-semibold")}>{formatCurrency(row.sum_cents)}</td>
              </tr>
            ))}
          </tbody>
          <tfoot className="sticky bottom-0 z-20 bg-surface-raised">
            <tr className="total-row border-t border-border">
              <td className="sticky left-0 z-30 bg-surface-raised pl-5 pr-3 py-3 text-left font-medium text-text-main">{uk.summary.grandTotal}</td>
              <td className={td} />
              {stores.map((store, i) => (
                <Fragment key={store.id}>
                  <td className={cn(td, "whitespace-nowrap")}>{formatCurrency(storeTotals[i] || 0)}</td>
                  {store.calculation_enabled && <td className={td}>{storeCalcTotals[i]}</td>}
                </Fragment>
              ))}
              <td className={cn(td, "border-l border-border")}>{totalQuantity}</td>
              {withCalc && <td className={td}>{totalCalc}</td>}
              <td className={cn(td, "whitespace-nowrap text-base font-semibold")}>{formatCurrency(grandTotal)}</td>
            </tr>
          </tfoot>
        </table>
      </div>

      {/* Narrow screens: one ruled row per product; the store breakdown opens on demand. */}
      <ul className="divide-y divide-border md:hidden">
        {rows.map((row, idx) => (
          <li key={`${row.name}-${row.price_cents}-${idx}`}>{mobileRow(row)}</li>
        ))}
      </ul>
      {mobileRow()}
    </>
  );
}
