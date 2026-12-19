/**
 * «Неробочі дні»: dates a reviewer marks as not worked, for one division or all of them. The midnight close does not
 * flag such a day or send a notice about it, and marking a day already flagged clears its «Не надіслано вчасно» marks.
 */

import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { CalendarOff, X } from "lucide-react";
import { reportsApi } from "@/modules/reports/api";
import { uk, formatDayShort } from "@/modules/reports/i18n";
import { todayIso } from "@/platform/i18n";
import { Button } from "@/ui/Button";
import { DayPicker } from "@/ui/DayPicker";
import { Input } from "@/ui/Input";
import { Notice, type NoticeMessage } from "@/ui/Notice";

const t = uk.daysOff;

export interface StoreRef {
  id: number;
  name: string;
}

/** Marks days off and reports the result; shared by the list's quick buttons and the form. */
export function useMarkDaysOff(onDone: (msg: NoticeMessage) => void) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (calls: { from: string; to?: string; store_id?: number; note?: string }[]) => {
      let cleared = 0;
      for (const c of calls) cleared += (await reportsApi.addDaysOff(c)).cleared;
      return cleared;
    },
    onSuccess: (cleared) => {
      onDone({ kind: "ok", text: t.marked(cleared) });
      void qc.invalidateQueries();
    },
    onError: (e: Error) => onDone({ kind: "err", text: e.message }),
  });
}

export function DaysOffSection({ period, stores }: { period: string; stores: StoreRef[] }) {
  const qc = useQueryClient();
  const [notice, setNotice] = useState<NoticeMessage | null>(null);
  const [open, setOpen] = useState(false);
  const today = todayIso();
  const [from, setFrom] = useState(today);
  const [to, setTo] = useState(today);
  const [store, setStore] = useState(0);
  const [note, setNote] = useState("");
  const list = useQuery({ queryKey: ["adminDaysOff", period], queryFn: () => reportsApi.daysOff(period) });
  const mark = useMarkDaysOff(setNotice);
  const remove = useMutation({
    mutationFn: (d: { store_id: number; day: string }) => reportsApi.removeDayOff(d.store_id, d.day),
    onSuccess: () => {
      setNotice({ kind: "ok", text: t.removed });
      void qc.invalidateQueries({ queryKey: ["adminDaysOff"] });
    },
    onError: (e: Error) => setNotice({ kind: "err", text: e.message }),
  });

  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    if (to < from) {
      setNotice({ kind: "err", text: t.reversed });
      return;
    }
    mark.mutate([{ from, to, store_id: store || undefined, note: note.trim() || undefined }], {
      onSuccess: () => {
        setOpen(false);
        setNote("");
      },
    });
  };

  const days = list.data ?? [];
  return (
    <div className="space-y-4">
      <Notice message={notice} onDismiss={() => setNotice(null)} dismissLabel={uk.common.close} />
      {!open && (
        <Button type="button" variant="outline" onClick={() => setOpen(true)}>
          <CalendarOff className="h-4 w-4" aria-hidden="true" />
          {t.add}
        </Button>
      )}
      {open && (
        <form onSubmit={submit} className="space-y-4 rounded-card border border-border p-4" aria-label={t.add}>
          <div className="grid gap-4 sm:grid-cols-2">
            <div>
              <span className="mb-1.5 block text-sm font-medium text-text-main">{t.from}</span>
              <DayPicker compact value={from} onChange={(d) => { setFrom(d); if (to < d) setTo(d); }} labels={{ previous: t.from, next: t.from, day: t.from }} />
            </div>
            <div>
              <span className="mb-1.5 block text-sm font-medium text-text-main">{t.to}</span>
              <DayPicker compact value={to} onChange={setTo} labels={{ previous: t.to, next: t.to, day: t.to }} />
            </div>
            <label className="block">
              <span className="mb-1.5 block text-sm font-medium text-text-main">{t.division}</span>
              <select
                value={store}
                onChange={(e) => setStore(Number(e.target.value))}
                className="h-11 w-full rounded-control border border-border bg-surface px-3 text-[0.9375rem] text-text-main"
              >
                <option value={0}>{t.allDivisions}</option>
                {stores.map((s) => (
                  <option key={s.id} value={s.id}>
                    {s.name}
                  </option>
                ))}
              </select>
            </label>
            <label className="block">
              <span className="mb-1.5 block text-sm font-medium text-text-main">{t.note}</span>
              <Input value={note} maxLength={300} onChange={(e) => setNote(e.target.value)} placeholder={t.notePlaceholder} />
            </label>
          </div>
          <p className="text-sm text-text-muted">{t.hint}</p>
          <div className="flex flex-wrap gap-2">
            <Button type="submit" isLoading={mark.isPending}>
              {t.save}
            </Button>
            <Button type="button" variant="ghost" onClick={() => setOpen(false)}>
              {uk.common.cancel}
            </Button>
          </div>
        </form>
      )}
      {days.length === 0 ? (
        <p className="text-sm text-text-muted">{t.none}</p>
      ) : (
        <ul className="divide-y divide-border">
          {days.map((d) => (
            <li key={`${d.store_id}-${d.day}`} className="flex items-center gap-3 px-1 py-2">
              <span className="figure w-24 shrink-0 font-medium text-text-main">{formatDayShort(d.day)}</span>
              <span className="min-w-0 flex-1 text-sm">
                <span className="text-text-main">{d.store_name}</span>
                {d.note && <span className="text-text-muted"> · {d.note}</span>}
                <span className="block text-xs text-text-muted">{d.by}</span>
              </span>
              <Button
                type="button"
                variant="ghost"
                size="icon"
                aria-label={t.remove(formatDayShort(d.day), d.store_name)}
                onClick={() => remove.mutate({ store_id: d.store_id, day: d.day })}
              >
                <X className="h-4 w-4" aria-hidden="true" />
              </Button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
