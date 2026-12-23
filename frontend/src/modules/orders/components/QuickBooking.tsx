/**
 * «Забронювати час»: a slot booked ahead with the least there can be to it: a day, a time and a name or a phone number.
 * It makes a draft whose hall is kept to the end of that day; the desk opens it later and fills in the rest.
 */

import { useRef, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useToday } from "@/platform/businessDay";
import { Button } from "@/ui/Button";
import { DayPicker } from "@/ui/DayPicker";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/ui/Dialog";
import { Input } from "@/ui/Input";
import { Select } from "@/ui/Select";
import { TimeGrid, timesBetween } from "@/ui/TimeGrid";
import { errorCode, ordersApi } from "../api";
import { emptyBooking, emptyForm, toInput } from "../draft";
import { formatDayShort, uk } from "../i18n";
import { problemsOf } from "../problems";
import type { Order } from "../types";
import { newClientKey } from "../useOrderDraft";
import { Field } from "./ContractFields";
import { ProviderPicker } from "./Provider";

const t = uk.orders;
const ANY_TIMES = timesBetween("06:00", "21:00");

/** What the dialog opens with: the day in view and, from a press on the schedule, the hall and the time. */
export interface SlotDraft {
  day: string;
  place?: number;
  start?: string;
}

export function QuickBooking({ slot, onClose, onBooked }: { slot: SlotDraft | null; onClose: () => void; onBooked: (o: Order) => void }) {
  return (
    <Dialog open={slot !== null} onOpenChange={(o) => !o && onClose()}>
      <DialogContent>{slot && <Body slot={slot} onClose={onClose} onBooked={onBooked} />}</DialogContent>
    </Dialog>
  );
}

function Body({ slot, onClose, onBooked }: { slot: SlotDraft; onClose: () => void; onBooked: (o: Order) => void }) {
  const today = useToday();
  const qc = useQueryClient();
  const [day, setDay] = useState(slot.day < today ? today : slot.day);
  const [place, setPlace] = useState(slot.place ?? 0);
  const [start, setStart] = useState(slot.start ?? "");
  const [name, setName] = useState("");
  const [contact, setContact] = useState("");
  const [provider, setProvider] = useState({ id: 0, name: "" });
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  // One key per opened dialog: a retry after a lost answer finds the booking it already made.
  const key = useRef(newClientKey());

  const catalog = useQuery({ queryKey: ["orders", "catalog"], queryFn: ordersApi.catalog, staleTime: 5 * 60_000 });
  const availability = useQuery({
    queryKey: ["orders", "availability", day, 0],
    queryFn: () => ordersApi.availability(day),
    enabled: Boolean(catalog.data?.bookings),
  });
  const halls = (availability.data?.places ?? []).filter((p) => p.kind === "mourning_house" || p.kind === "morgue");
  const hall = halls.find((p) => p.id === place);
  // No answer yet for a chosen hall: no times rather than times that may be taken.
  const times = place ? (hall?.free_starts ?? []) : ANY_TIMES;
  const chosen = times.includes(start) ? start : "";

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!chosen) return setError(t.bookNeedsTime);
    if (!name.trim() && !contact.trim()) return setError(t.bookNeedsName);
    setError("");
    setBusy(true);
    const form = emptyForm(day);
    form.deceased = name.trim();
    form.details = { ...form.details, contact: contact.trim(), provider_id: provider.id, provider: provider.name };
    form.booking = { ...emptyBooking(), ritual: { place_id: place, start: chosen } };
    try {
      const o = await ordersApi.createDraft({ ...toInput(form), client_key: key.current, reserve: true });
      void qc.invalidateQueries({ queryKey: ["orders"] });
      onBooked(o);
    } catch (err) {
      setError(problemsOf(err)[0]?.message ?? (err as Error).message);
      if (errorCode(err).startsWith("busy")) void availability.refetch();
    } finally {
      setBusy(false);
    }
  };

  return (
    <form onSubmit={submit} className="space-y-4">
      <DialogHeader>
        <DialogTitle>{t.bookSlot}</DialogTitle>
        <DialogDescription>{t.bookSlotText}</DialogDescription>
      </DialogHeader>
      <DayPicker strip value={day} onChange={setDay} labels={{ previous: t.funeralDatePrev, next: t.funeralDateNext, day: t.funeralDate }} />
      {halls.length > 0 && (
        <Field label={t.bookHall} hint={place ? undefined : t.bookNoHallHint}>
          <Select value={place} onChange={(e) => setPlace(Number(e.target.value))}>
            <option value={0}>{t.bookNoHall}</option>
            {halls.map((p) => (
              <option key={p.id} value={p.id}>
                {p.name} — {t.freeCount(p.free_starts.length)}
              </option>
            ))}
          </Select>
        </Field>
      )}
      <div>
        <p id="slot-time" className="mb-1.5 text-sm font-medium text-text-main">
          {t.bookTime}
          {chosen && <span className="figure ml-2 font-semibold text-primary">{chosen}</span>}
        </p>
        {times.length === 0 && !availability.isPending ? <p className="text-sm text-text-muted">{t.noFreeStarts}</p> : <TimeGrid labelledBy="slot-time" times={times} value={chosen} onChange={setStart} />}
      </div>
      <div className="grid gap-4 sm:grid-cols-2">
        <Field label={t.bookName}>
          <Input value={name} maxLength={200} onChange={(e) => setName(e.target.value)} />
        </Field>
        <Field label={t.bookContact}>
          <Input value={contact} maxLength={100} autoComplete="off" onChange={(e) => setContact(e.target.value)} />
        </Field>
      </div>
      <ProviderPicker value={provider.id} name={provider.name} providers={catalog.data?.providers ?? []} onChange={setProvider} />
      {error && (
        <p role="alert" className="text-sm font-medium text-destructive">
          {error}
        </p>
      )}
      {/* In sight while the times scroll. */}
      <DialogFooter className="sticky -bottom-5 bg-surface py-3 sm:-bottom-6">
        <Button type="button" variant="ghost" onClick={onClose}>
          {uk.common.cancel}
        </Button>
        <Button type="submit" isLoading={busy}>
          {t.bookAction}
          {chosen && ` · ${formatDayShort(day)}, ${chosen}`}
        </Button>
      </DialogFooter>
    </form>
  );
}
