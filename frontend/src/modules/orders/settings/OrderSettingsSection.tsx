/** Administration → «Служби й номери договорів»: the private providers and each division's contract numbers. */

import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import type { AdminSectionProps } from "@/platform/modules";
import { Button } from "@/ui/Button";
import { Input } from "@/ui/Input";
import { LedgerSection } from "@/ui/LedgerSection";
import { QueryError } from "@/ui/QueryError";
import { SkeletonRows } from "@/ui/Skeleton";
import { Switch } from "@/ui/Switch";
import { orderSettingsApi } from "../api";
import { uk } from "../i18n";
import { problemsOf } from "../problems";
import type { Numbering, OrderSettings, Provider } from "../types";

const t = uk.orders.settings;
const KEY = ["orders", "settings"];

type Save = (request: Promise<OrderSettings>, done?: () => void) => void;

function ProviderRow({ p, save, busy }: { p: Provider; save: Save; busy: boolean }) {
  const [name, setName] = useState(p.name);
  const changed = name.trim() !== p.name && name.trim() !== "";
  return (
    <li className="flex flex-wrap items-center gap-2 py-2">
      <Input className="min-w-0 flex-[1_1_14rem]" value={name} maxLength={60} aria-label={t.rename(p.name)} onChange={(e) => setName(e.target.value)} />
      {p.archived && <span className="text-sm text-text-muted">{t.archived}</span>}
      {changed && (
        <Button type="button" disabled={busy} onClick={() => save(orderSettingsApi.setProvider(p.id, { name, archived: p.archived }))}>
          {t.save}
        </Button>
      )}
      <Button type="button" variant="ghost" disabled={busy} onClick={() => save(orderSettingsApi.setProvider(p.id, { name: p.name, archived: !p.archived }))}>
        {p.archived ? t.restore : t.archive}
      </Button>
    </li>
  );
}

function NumberingRow({ n, save, busy }: { n: Numbering; save: Save; busy: boolean }) {
  const [prefix, setPrefix] = useState(n.prefix);
  const [next, setNext] = useState(String(n.next));
  const number = Number(next);
  const valid = /^\d+$/.test(next) && number >= 1 && number <= 99_999_999;
  const changed = prefix.trim() !== n.prefix || number !== n.next;
  const put = (auto: boolean) => save(orderSettingsApi.setNumbering(n.organisation_id, { auto, prefix: prefix.trim(), next: number }));
  return (
    <li className="space-y-2 py-3">
      <div className="flex min-h-touch items-center justify-between gap-4">
        <span className="min-w-0 font-medium text-text-main">{n.organisation_name}</span>
        <Switch label={`${t.numbering}: ${n.organisation_name}`} onText={t.auto} offText={t.manual} checked={n.auto} disabled={busy || !valid} onChange={put} />
      </div>
      <div className="flex flex-wrap items-end gap-3">
          <label className="block w-32">
            <span className="mb-1.5 block text-sm font-medium text-text-main">{t.prefix}</span>
            <Input value={prefix} maxLength={10} onChange={(e) => setPrefix(e.target.value)} />
          </label>
          <label className="block w-40">
            <span className="mb-1.5 block text-sm font-medium text-text-main">{t.next}</span>
            <Input className="figure" inputMode="numeric" value={next} maxLength={8} aria-invalid={!valid} onChange={(e) => setNext(e.target.value.trim())} />
          </label>
          {changed && (
            <Button type="button" disabled={busy || !valid} onClick={() => put(n.auto)}>
              {t.save}
            </Button>
          )}
          {(n.auto || !valid) && <p className={valid ? "w-full text-sm text-text-muted" : "w-full text-sm text-destructive"}>{valid ? t.sample(`${prefix.trim()}${number}`) : t.nextBad}</p>}
      </div>
    </li>
  );
}

export default function OrderSettingsSection({ notify }: AdminSectionProps) {
  const qc = useQueryClient();
  const [name, setName] = useState("");
  const settings = useQuery({ queryKey: KEY, queryFn: orderSettingsApi.get });
  const change = useMutation({ mutationFn: (request: Promise<OrderSettings>) => request });
  const save: Save = (request, done) =>
    change.mutate(request, {
      onSuccess: (s) => {
        qc.setQueryData(KEY, s);
        void qc.invalidateQueries({ queryKey: ["orders", "catalog"] });
        notify(t.saved);
        done?.();
      },
      onError: (err) => notify(problemsOf(err)[0]?.message ?? err.message, "err"),
    });
  const busy = change.isPending;

  if (settings.isPending) return <SkeletonRows rows={5} />;
  if (settings.isError) return <QueryError error={settings.error} onRetry={() => void settings.refetch()} />;
  const { providers, numbering } = settings.data;
  return (
    <div className="max-w-3xl space-y-8">
      <LedgerSection id="providers" title={t.providers} description={t.providersHint}>
        {providers.length === 0 ? (
          <p className="py-4 text-sm text-text-muted">{t.noProviders}</p>
        ) : (
          <ul className="divide-y divide-border">
            {providers.map((p) => (
              <ProviderRow key={`${p.id}:${p.name}`} p={p} save={save} busy={busy} />
            ))}
          </ul>
        )}
        <form
          className="flex flex-wrap gap-2 border-t border-border pb-4 pt-3"
          onSubmit={(e) => {
            e.preventDefault();
            if (name.trim()) save(orderSettingsApi.addProvider(name), () => setName(""));
          }}
        >
          <Input className="min-w-0 flex-[1_1_14rem]" value={name} maxLength={60} aria-label={t.newProvider} placeholder={t.newProvider} onChange={(e) => setName(e.target.value)} />
          <Button type="submit" disabled={busy || !name.trim()}>
            {t.add}
          </Button>
        </form>
      </LedgerSection>
      <LedgerSection id="numbering" title={t.numbering} description={t.numberingHint}>
        <ul className="divide-y divide-border">
          {numbering.map((n) => (
            <NumberingRow key={`${n.organisation_id}:${n.prefix}:${n.next}`} n={n} save={save} busy={busy} />
          ))}
        </ul>
      </LedgerSection>
    </div>
  );
}
