import React, { useState, useEffect } from "react";
import { useSearchParams } from "react-router-dom";
import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { accessApi } from "@/platform/access/api";
import { ukPlatform as uk, formatDateTime, shiftDay } from "@/platform/i18n";
import { useToday } from "@/platform/businessDay";
import { DayPicker } from "@/ui/DayPicker";
import { LedgerSection } from "@/ui/LedgerSection";
import { Button } from "@/ui/Button";
import { Input } from "@/ui/Input";
import { Filter, RefreshCw } from "lucide-react";
import { Select } from "@/ui/Select";
import { cn } from "@/ui/utils";

const t = uk.logs;

const PAGE = 200;

type Range = keyof typeof t.ranges;

/** The first and last day a range covers; undefined leaves that side open. */
function daysOf(range: Range, day: string, today: string): { from?: string; to?: string } {
  switch (range) {
    case "today":
      return { from: today };
    case "week":
      return { from: shiftDay(today, -6) };
    case "month":
      return { from: shiftDay(today, -29) };
    case "day":
      return { from: day, to: day };
    default:
      return {};
  }
}

export default function AuditLogSection() {
  const today = useToday();
  const [searchParams, setSearchParams] = useSearchParams();

  const urlLogin = searchParams.get("login") || "";
  const urlAction = searchParams.get("action") || "";
  const urlRange = searchParams.get("range") ?? "";
  const range: Range = urlRange in t.ranges ? (urlRange as Range) : "all";
  const urlDay = searchParams.get("day") ?? "";
  const day = /^\d{4}-\d{2}-\d{2}$/.test(urlDay) ? urlDay : today;

  const [loginInput, setLoginInput] = useState(urlLogin);
  const [actionInput, setActionInput] = useState(urlAction);

  useEffect(() => {
    setLoginInput(urlLogin);
    setActionInput(urlAction);
  }, [urlLogin, urlAction]);

  const { data: actionsList } = useQuery({
    queryKey: ["adminLogActions"],
    queryFn: () => accessApi.logActions(),
  });

  const { data, isLoading, isFetching, isFetchingNextPage, hasNextPage, fetchNextPage, error, refetch } = useInfiniteQuery({
    queryKey: ["adminLogs", urlLogin, urlAction, range, range === "day" ? day : today],
    queryFn: ({ pageParam }) =>
      accessApi.logs({ limit: PAGE, login: urlLogin.trim() || undefined, action: urlAction.trim() || undefined, ...daysOf(range, day, today), before: pageParam || undefined }),
    initialPageParam: 0,
    getNextPageParam: (last) => (last.length === PAGE ? last[last.length - 1].id : undefined),
  });

  const setParam = (change: (next: URLSearchParams) => void) => {
    const next = new URLSearchParams(searchParams);
    change(next);
    setSearchParams(next);
  };

  const handleFilterSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    setParam((next) => {
      for (const [key, value] of [["login", loginInput.trim()], ["action", actionInput.trim()]]) {
        if (value) next.set(key, value);
        else next.delete(key);
      }
    });
  };

  const logEntries = data?.pages.flat() ?? [];

  return (
    <div className="space-y-6">
      <form onSubmit={handleFilterSubmit} className="flex flex-col gap-3 sm:flex-row sm:flex-wrap sm:items-center">
        <Input
          value={loginInput}
          onChange={(e) => setLoginInput(e.target.value)}
          placeholder={t.loginFilter}
          autoCapitalize="none"
          aria-label={t.login}
          className="sm:max-w-[16rem]"
        />
        <Select
          value={actionInput}
          onChange={(e) => setActionInput(e.target.value)}
          aria-label={t.action}
          className="sm:w-60"
        >
          <option value="">{t.allActions}</option>
          {(actionsList || []).map((item) => (
            <option key={item} value={item}>
              {item}
            </option>
          ))}
        </Select>
        <Select
          value={range}
          onChange={(e) =>
            setParam((next) => {
              if (e.target.value === "all") next.delete("range");
              else next.set("range", e.target.value);
              next.delete("day");
            })
          }
          aria-label={t.range}
          className="sm:w-48"
        >
          {Object.entries(t.ranges).map(([id, label]) => (
            <option key={id} value={id}>
              {label}
            </option>
          ))}
        </Select>
        {range === "day" && <DayPicker value={day} onChange={(d) => setParam((next) => next.set("day", d))} labels={t.dayLabels} />}
        <div className="flex gap-2">
          <Button type="submit" variant="outline" disabled={isLoading} className="flex-1 sm:flex-none">
            <Filter className="h-4 w-4" aria-hidden="true" />
            {t.filter}
          </Button>
          <Button type="button" variant="ghost" size="icon" onClick={() => refetch()} disabled={isFetching} aria-label={t.refresh} title={t.refresh}>
            <RefreshCw className={cn("h-4 w-4", isFetching && "animate-spin")} aria-hidden="true" />
          </Button>
        </div>
      </form>

      {error && (
        <div role="alert" className="flex flex-wrap items-center justify-between gap-3 border-l-2 border-destructive bg-destructive/10 px-3 py-2 text-sm text-destructive">
          <span>{error instanceof Error ? error.message : t.loadError}</span>
          <Button variant="outline" size="sm" onClick={() => refetch()}>
            {t.retry}
          </Button>
        </div>
      )}

      <LedgerSection
        id="audit-entries"
        title={t.entries}
        description={isLoading ? undefined : t.shown(logEntries.length)}
      >
        {isLoading ? (
          <p className="py-8 text-sm text-text-muted">{t.loading}</p>
        ) : logEntries.length === 0 ? (
          <p className="py-8 text-sm text-text-muted">{t.noLogs}</p>
        ) : (
          <>
            <div className="hidden grid-cols-[10.5rem_minmax(0,8rem)_minmax(0,12rem)_minmax(0,1fr)] gap-x-4 border-b border-border px-1 py-2 text-xs font-medium text-text-muted md:grid">
              <span>{t.columns.time}</span>
              <span>{t.columns.user}</span>
              <span>{t.columns.action}</span>
              <span>{t.columns.detail}</span>
            </div>
            <ul className="divide-y divide-border text-sm">
              {logEntries.map((entry) => (
                <li
                  key={entry.id}
                  className="grid grid-cols-[minmax(0,1fr)_auto] gap-x-4 gap-y-1 px-1 py-3 md:grid-cols-[10.5rem_minmax(0,8rem)_minmax(0,12rem)_minmax(0,1fr)]"
                >
                  <span className="figure col-start-2 row-start-1 text-right text-xs text-text-muted md:col-start-auto md:row-start-auto md:text-left">
                    <span className="block text-text-main">{formatDateTime(entry.ts)}</span>
                    {entry.ip && <span className="block">{entry.ip}</span>}
                  </span>
                  <span className="col-start-1 row-start-1 min-w-0 md:col-start-auto md:row-start-auto">
                    <span className="block font-medium text-text-main [overflow-wrap:anywhere]">{entry.login}</span>
                    <span className="block text-xs text-text-muted">{entry.role}</span>
                  </span>
                  <span className="col-span-2 font-medium text-text-main md:col-span-1">{entry.action}</span>
                  <span className="col-span-2 break-words text-text-muted [overflow-wrap:anywhere] md:col-span-1">{entry.detail}</span>
                </li>
              ))}
            </ul>
          </>
        )}
        {hasNextPage && (
          <div className="border-t border-border px-1 py-3">
            <Button type="button" variant="outline" onClick={() => void fetchNextPage()} isLoading={isFetchingNextPage} disabled={isFetching}>
              {t.more}
            </Button>
          </div>
        )}
      </LedgerSection>
    </div>
  );
}
