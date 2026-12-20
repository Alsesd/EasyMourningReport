/** Management dashboard: business figures from every module the caller may see, for one month. */

import { P } from "@/platform/access/api";
import { useAuth } from "@/platform/auth/AuthContext";
import { useToday } from "@/platform/businessDay";
import { SkeletonRows } from "@/ui/Skeleton";
import { useSearchParams } from "react-router-dom";
import { QueryError } from "@/ui/QueryError";
import { useQuery } from "@tanstack/react-query";
import { dashboardApi } from "@/modules/management/api";
import { BarSeries, RankedRows, Tiles } from "@/modules/management/components/blocks";
import { uk } from "@/modules/management/i18n";
import { LedgerSection } from "@/ui/LedgerSection";
import { PageHeader } from "@/ui/PageHeader";
import { PeriodPicker } from "@/ui/PeriodPicker";

const t = uk.management;
const REFRESH_MS = 60000;

export default function DashboardPage() {
  const { can } = useAuth();
  const subtitle = can(P.systemManage) ? `${t.subtitle} ${t.systemHint}` : t.subtitle;
  const [params, setParams] = useSearchParams();
  const today = useToday();
  const requested = params.get("period");
  const period = requested && /^\d{4}-(0[1-9]|1[0-2])$/.test(requested) ? requested : today.slice(0, 7);
  const setPeriod = (value: string) => {
    const next = new URLSearchParams(params);
    next.set("period", value);
    setParams(next);
  };
  const { data, isLoading, isError, error, refetch } = useQuery({
    queryKey: ["dashboard", period],
    queryFn: () => dashboardApi.get(period),
    refetchInterval: REFRESH_MS,
  });

  return (
    <div className="mx-auto max-w-[1180px] space-y-5">
      <PageHeader className="pb-0" title={t.title} meta={subtitle} actions={<PeriodPicker value={period} onChange={setPeriod} labels={{ previous: t.previousMonth, next: t.nextMonth, month: t.month }} />} />
      {isLoading ? (
        <SkeletonRows rows={3} />
      ) : isError ? (
        <QueryError error={error} onRetry={() => void refetch()} />
      ) : !data || data.blocks.length === 0 ? (
        <p className="text-sm text-text-muted">{t.empty}</p>
      ) : (
        data.blocks.map((b) => (
          <LedgerSection key={b.key} id={`dash-${b.key}`} title={b.title} description={b.description}>
            {(b.tiles ?? []).length > 0 && <Tiles tiles={b.tiles ?? []} />}
            {(b.series ?? []).map((s) => (
              <BarSeries key={s.title} series={s} />
            ))}
            <div className="grid gap-x-8 md:grid-cols-2">
              {(b.lists ?? []).map((l) => (
                <RankedRows key={l.title} list={l} />
              ))}
            </div>
          </LedgerSection>
        ))
      )}
    </div>
  );
}
