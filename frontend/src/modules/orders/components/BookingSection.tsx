/**
 * «Обряд і транспорт»: the ritual place with its free starts, the delivery of the deceased and the carrying-out,
 * each with a car picker that shows which cars are busy at that time. The hold button goes right under them
 * (`children`). Free times come from the server; it re-checks everything on hold and «Готово».
 */

import type { ReactNode } from "react";
import { Plus, X } from "lucide-react";
import { Button } from "@/ui/Button";
import { Input } from "@/ui/Input";
import { TimeField } from "@/ui/TimeField";
import { Select } from "@/ui/Select";
import { cn } from "@/ui/utils";
import { emptyTrip, fromMinutes, nearest, overlaps, problemFor, toMinutes, tripWindow, type OrderForm } from "../draft";
import { uk } from "../i18n";
import type { Availability, BusySpan, Booking, CarSlots, Problem, TripPick } from "../types";

const t = uk.orders;

type Update = (change: (f: OrderForm) => OrderForm, mode?: "text" | "now") => void;

function setBooking(update: Update, change: (b: Booking) => Booking, mode: "text" | "now" = "now") {
  update((f) => ({ ...f, booking: change(f.booking) }), mode);
}

function FieldError({ text, id }: { text?: string; id?: string }) {
  if (!text) return null;
  return (
    <p id={id} className="mt-1 text-sm text-destructive">
      {text}
    </p>
  );
}

function Label({ htmlFor, children }: { htmlFor?: string; children: ReactNode }) {
  return (
    <label htmlFor={htmlFor} className="mb-1.5 block text-sm font-medium text-text-main">
      {children}
    </label>
  );
}

export function spanText(b: BusySpan): string {
  const who = b.mine ? t.yours : b.hold ? t.hold : b.label || t.otherDesk;
  return `${b.start}–${b.end} · ${who}`;
}

function Part({ title, onRemove, children }: { title: string; onRemove?: () => void; children: ReactNode }) {
  return (
    <fieldset aria-label={title} className="space-y-4 rounded-card border border-border p-4">
      <div className="flex min-h-touch items-center justify-between gap-2">
        <p className="text-sm font-semibold text-text-main">{title}</p>
        {onRemove && (
          <Button type="button" variant="ghost" size="sm" className="-mr-3" onClick={onRemove} aria-label={`${t.removePart}: ${title}`}>
            <X className="h-4 w-4" aria-hidden="true" />
            {t.removePart}
          </Button>
        )}
      </div>
      {children}
    </fieldset>
  );
}

/** What is free instead of a taken hall or car, one press each. */
function Alternatives({ label, options }: { label: string; options: { key: string | number; text: string; pick: () => void }[] }) {
  if (options.length === 0) return null;
  return (
    <div className="mt-2 flex flex-wrap items-center gap-1.5 text-sm">
      <span className="text-text-muted">{label}</span>
      {options.map((o) => (
        <button
          key={o.key}
          type="button"
          onClick={o.pick}
          className="figure min-h-touch rounded-control border border-primary/40 bg-surface px-3 text-primary transition-colors hover:bg-primary-soft focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-primary"
        >
          {o.text}
        </button>
      ))}
    </div>
  );
}

/** A car list: free cars first; a car busy in the part's window is disabled unless it is the chosen one (then flagged). */
function CarSelect({
  id,
  value,
  cars,
  window,
  onChange,
  disabled,
  invalid,
}: {
  id: string;
  value: number;
  cars: CarSlots[];
  window: [number, number] | null;
  onChange: (id: number) => void;
  disabled?: boolean;
  invalid?: boolean;
}) {
  const clash = (c: CarSlots) =>
    Boolean(window && c.busy.some((b) => !b.mine && overlaps(window[0], window[1], toMinutes(b.start), b.end === "24:00" ? 1440 : toMinutes(b.end))));
  const sorted = [...cars].sort((a, b) => Number(clash(a)) - Number(clash(b)));
  const chosen = cars.find((c) => c.id === value);
  return (
    <div>
      <Label htmlFor={id}>{t.car}</Label>
      <Select id={id} value={value || ""} disabled={disabled} aria-invalid={invalid || (chosen ? clash(chosen) : false)} onChange={(e) => onChange(Number(e.target.value) || 0)}>
        <option value="">{t.noCar}</option>
        {sorted.map((c) => {
          const busy = clash(c);
          const others = c.busy.filter((b) => !b.mine);
          const state = busy ? t.carClash : others.length ? t.carBusy(others.map((b) => `${b.start}–${b.end}`).join(", ")) : t.carFree;
          return (
            <option key={c.id} value={c.id} disabled={busy && c.id !== value}>
              {c.plate}
              {c.label ? ` · ${c.label}` : ""} — {state}
            </option>
          );
        })}
      </Select>
      {chosen && clash(chosen) && (
        <>
          <p className="mt-1 text-sm text-destructive">{t.carClash}</p>
          {!disabled && <Alternatives label={t.freeCars} options={sorted.filter((c) => !clash(c)).slice(0, 4).map((c) => ({ key: c.id, text: c.plate, pick: () => onChange(c.id) }))} />}
        </>
      )}
    </div>
  );
}

export function BookingSection({
  form,
  update,
  availability,
  problems,
  disabled,
  children,
}: {
  form: OrderForm;
  update: Update;
  availability: Availability | undefined;
  problems: Problem[];
  disabled?: boolean;
  children?: ReactNode;
}) {
  const b = form.booking;
  const places = availability?.places ?? [];
  const cars = availability?.cars ?? [];
  const ritualPlaces = places.filter((p) => p.kind === "mourning_house" || p.kind === "morgue");
  const ritualMinutes = availability?.ritual_minutes ?? 60;
  const tripMinutes = availability?.trip_minutes ?? 120;
  const chosenPlace = places.find((p) => p.id === b.ritual?.place_id);
  const startTaken = Boolean(b.ritual?.start && chosenPlace && !chosenPlace.free_starts.includes(b.ritual.start));

  const pickRitual = (patch: Partial<NonNullable<Booking["ritual"]>>) =>
    setBooking(update, (x) => ({ ...x, ritual: { place_id: x.ritual?.place_id ?? 0, start: x.ritual?.start ?? "", ...patch } }));

  const setTrip = (part: "delivery" | "carriers", patch: Partial<TripPick>, mode: "text" | "now" = "now") =>
    setBooking(update, (x) => ({ ...x, [part]: { ...(x[part] ?? emptyTrip()), ...patch } }), mode);

  return (
    <div className="space-y-4">
      {/* Ritual */}
      {b.ritual && (
        <Part title={t.ritual} onRemove={disabled ? undefined : () => setBooking(update, (x) => ({ ...x, ritual: null }))}>
          <div>
            <Label htmlFor="ritual-place">{t.ritualPlace}</Label>
            <Select
              id="ritual-place"
              value={b.ritual.place_id || ""}
              disabled={disabled}
              aria-invalid={Boolean(problemFor(problems, "booking.ritual.place_id"))}
              onChange={(e) => setBooking(update, (x) => ({ ...x, ritual: { place_id: Number(e.target.value) || 0, start: x.ritual?.start ?? "" } }))}
            >
              <option value="">{t.ritualPick}</option>
              {ritualPlaces.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.name}
                </option>
              ))}
            </Select>
            <FieldError text={problemFor(problems, "booking.ritual.place_id")} />
          </div>
          {chosenPlace && (
            <div>
              <p className="mb-1.5 text-sm font-medium text-text-main" id="ritual-starts">
                {t.freeStarts}
                {b.ritual.start && <span className="ml-2 font-normal text-text-muted">· {t.ritualStart}: {b.ritual.start}</span>}
              </p>
              {chosenPlace.free_starts.length === 0 ? (
                <p className="text-sm text-text-muted">{t.noFreeStarts}</p>
              ) : (
                <div role="radiogroup" aria-labelledby="ritual-starts" className="grid grid-cols-[repeat(auto-fill,minmax(4rem,1fr))] gap-1.5">
                  {chosenPlace.free_starts.map((s) => {
                    const on = b.ritual?.start === s;
                    return (
                      <button
                        key={s}
                        type="button"
                        role="radio"
                        aria-checked={on}
                        disabled={disabled}
                        onClick={() => setBooking(update, (x) => ({ ...x, ritual: { place_id: x.ritual?.place_id ?? 0, start: s } }))}
                        className={cn(
                          "figure min-h-touch rounded-control border px-2 text-sm transition-colors focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-primary",
                          on ? "border-primary bg-primary text-primary-fg" : "border-border bg-surface text-text-main hover:border-text-muted/50",
                        )}
                      >
                        {s}
                      </button>
                    );
                  })}
                </div>
              )}
              {startTaken && <p className="mt-1 text-sm text-destructive">{t.busy(b.ritual.start, fromMinutes(toMinutes(b.ritual.start) + ritualMinutes))}</p>}
              {startTaken && !disabled && (
                <>
                  <Alternatives
                    label={t.nearestStarts}
                    options={nearest(chosenPlace.free_starts, b.ritual.start).map((s) => ({ key: s, text: s, pick: () => pickRitual({ start: s }) }))}
                  />
                  <Alternatives
                    label={t.freePlaces(b.ritual.start)}
                    options={ritualPlaces
                      .filter((p) => p.id !== chosenPlace.id && p.free_starts.includes(b.ritual?.start ?? ""))
                      .slice(0, 4)
                      .map((p) => ({ key: p.id, text: p.name, pick: () => pickRitual({ place_id: p.id }) }))}
                  />
                </>
              )}
              <FieldError text={problemFor(problems, "booking.ritual.start")} />
              {chosenPlace.busy.length > 0 && (
                <ul className="mt-2 space-y-0.5 text-sm text-text-muted">
                  {chosenPlace.busy.map((s, i) => (
                    <li key={i} className={cn(s.hold && "italic")}>
                      {spanText(s)}
                    </li>
                  ))}
                </ul>
              )}
            </div>
          )}
        </Part>
      )}

      {/* Delivery */}
      {b.delivery && (
        <Part title={t.delivery} onRemove={disabled ? undefined : () => setBooking(update, (x) => ({ ...x, delivery: null, same_car: false }))}>
          <div className="grid gap-4 sm:grid-cols-2">
            <div>
              <Label htmlFor="delivery-place">{t.pickup}</Label>
              <Select
                id="delivery-place"
                disabled={disabled}
                value={b.delivery.place_id || (b.delivery.departure ? "other" : "")}
                aria-invalid={Boolean(problemFor(problems, "booking.delivery.departure"))}
                onChange={(e) => {
                  const v = e.target.value;
                  setTrip("delivery", v === "other" || v === "" ? { place_id: 0 } : { place_id: Number(v), departure: "" });
                }}
              >
                <option value="">—</option>
                {ritualPlaces.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.name}
                  </option>
                ))}
                <option value="other">{t.pickupOther}</option>
              </Select>
              {!b.delivery.place_id && (
                <Input
                  className="mt-2"
                  aria-label={t.pickupText}
                  placeholder={t.pickupText}
                  value={b.delivery.departure}
                  disabled={disabled}
                  maxLength={300}
                  onChange={(e) => setTrip("delivery", { departure: e.target.value }, "text")}
                />
              )}
              <FieldError text={problemFor(problems, "booking.delivery.departure")} />
            </div>
            <div>
              <Label htmlFor="delivery-time">{t.time}</Label>
              <TimeField
                id="delivery-time"
                value={b.delivery.time}
                disabled={disabled}
                aria-invalid={Boolean(problemFor(problems, "booking.delivery.time"))}
                onChange={(v) => setTrip("delivery", { time: v }, "text")}
              />
              <FieldError text={problemFor(problems, "booking.delivery.time")} />
            </div>
            {!b.ritual && (
              <div className="sm:col-span-2">
                <Label htmlFor="delivery-destination">{t.destination}</Label>
                <Input
                  id="delivery-destination"
                  value={b.delivery.destination}
                  disabled={disabled}
                  maxLength={300}
                  onChange={(e) => setTrip("delivery", { destination: e.target.value }, "text")}
                />
                <FieldError text={problemFor(problems, "booking.delivery.destination")} />
              </div>
            )}
            <div className="sm:col-span-2">
              <CarSelect
                id="delivery-car"
                value={b.delivery.car_id}
                cars={cars}
                window={tripWindow(b, "delivery", ritualMinutes, tripMinutes)}
                disabled={disabled}
                invalid={Boolean(problemFor(problems, "booking.delivery.car_id"))}
                onChange={(id) => setTrip("delivery", { car_id: id })}
              />
              <FieldError text={problemFor(problems, "booking.delivery.car_id")} />
            </div>
          </div>
        </Part>
      )}

      {/* Carriers */}
      {b.carriers && (
        <Part title={t.carriers} onRemove={disabled ? undefined : () => setBooking(update, (x) => ({ ...x, carriers: null, same_car: false }))}>
          <div className="grid gap-4 sm:grid-cols-2">
            <div>
              <p className="mb-1.5 text-sm font-medium text-text-main" id="carriers-count">
                {t.carriersCount}
              </p>
              <div role="radiogroup" aria-labelledby="carriers-count" className="flex gap-2">
                {[4, 6].map((n) => (
                  <button
                    key={n}
                    type="button"
                    role="radio"
                    aria-checked={b.carriers?.count === n}
                    disabled={disabled}
                    onClick={() => setTrip("carriers", { count: n })}
                    className={cn(
                      "min-h-touch min-w-14 rounded-control border px-3 text-sm focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-primary",
                      b.carriers?.count === n ? "border-primary bg-primary text-primary-fg" : "border-border bg-surface text-text-main",
                    )}
                  >
                    {n}
                  </button>
                ))}
              </div>
              <FieldError text={problemFor(problems, "booking.carriers.count")} />
            </div>
            <div>
              <Label htmlFor="carriers-final">{t.finalKind}</Label>
              <Select
                id="carriers-final"
                disabled={disabled}
                value={b.carriers.final_kind}
                onChange={(e) => setTrip("carriers", { final_kind: e.target.value as TripPick["final_kind"], place_id: 0 })}
              >
                <option value="">—</option>
                <option value="cemetery">{t.cemetery}</option>
                <option value="cremation">{t.cremation}</option>
              </Select>
            </div>
            {b.carriers.final_kind && (
              <div className="sm:col-span-2">
                <Label htmlFor="carriers-place">{t.finalPlace}</Label>
                <Select
                  id="carriers-place"
                  disabled={disabled}
                  value={b.carriers.place_id || ""}
                  aria-invalid={Boolean(problemFor(problems, "booking.carriers.final"))}
                  onChange={(e) => setTrip("carriers", { place_id: Number(e.target.value) || 0 })}
                >
                  <option value="">—</option>
                  {places
                    .filter((p) => (b.carriers?.final_kind === "cemetery" ? p.kind === "cemetery" : p.kind === "morgue"))
                    .map((p) => (
                      <option key={p.id} value={p.id}>
                        {p.name}
                      </option>
                    ))}
                </Select>
              </div>
            )}
            <div className="sm:col-span-2">
              <FieldError text={problemFor(problems, "booking.carriers.final")} />
            </div>
            {b.ritual ? (
              <p className="text-sm text-text-muted sm:col-span-2">
                {b.ritual.start ? t.afterRitual(fromMinutes(toMinutes(b.ritual.start) + ritualMinutes)) : t.afterRitual("…")}
              </p>
            ) : (
              <div>
                <Label htmlFor="carriers-time">{t.carriersTime}</Label>
                <TimeField id="carriers-time" value={b.carriers.time} disabled={disabled} onChange={(v) => setTrip("carriers", { time: v }, "text")} />
                <FieldError text={problemFor(problems, "booking.carriers.time")} />
              </div>
            )}
            {b.delivery && (
              <label className="flex min-h-touch items-center gap-2 text-sm text-text-main sm:col-span-2">
                <input
                  type="checkbox"
                  className="h-5 w-5 accent-(--primary)"
                  checked={b.same_car}
                  disabled={disabled}
                  onChange={(e) => setBooking(update, (x) => ({ ...x, same_car: e.target.checked, carriers: x.carriers && e.target.checked ? { ...x.carriers, car_id: 0 } : x.carriers }))}
                />
                {t.sameCar}
              </label>
            )}
            {!(b.same_car && b.delivery) && (
              <div className="sm:col-span-2">
                <CarSelect
                  id="carriers-car"
                  value={b.carriers.car_id}
                  cars={cars}
                  window={tripWindow(b, "carriers", ritualMinutes, tripMinutes)}
                  disabled={disabled}
                  invalid={Boolean(problemFor(problems, "booking.carriers.car_id"))}
                  onChange={(id) => setTrip("carriers", { car_id: id })}
                />
                <FieldError text={problemFor(problems, "booking.carriers.car_id")} />
              </div>
            )}
          </div>
        </Part>
      )}
      {/* What can still be added, in one row */}
      {!disabled && !(b.ritual && b.delivery && b.carriers) && (
        <div className="grid gap-2 sm:flex sm:flex-wrap">
          {!b.ritual && (
            <Button type="button" variant="outline" onClick={() => setBooking(update, (x) => ({ ...x, ritual: { place_id: 0, start: "" } }))}>
              <Plus className="h-4 w-4" aria-hidden="true" />
              {t.ritual}
            </Button>
          )}
          {!b.delivery && (
            <Button type="button" variant="outline" onClick={() => setBooking(update, (x) => ({ ...x, delivery: emptyTrip() }))}>
              <Plus className="h-4 w-4" aria-hidden="true" />
              {t.delivery}
            </Button>
          )}
          {!b.carriers && (
            <Button type="button" variant="outline" onClick={() => setBooking(update, (x) => ({ ...x, carriers: emptyTrip({ count: 4 }) }))}>
              <Plus className="h-4 w-4" aria-hidden="true" />
              {t.carriers}
            </Button>
          )}
        </div>
      )}
      <FieldError text={problems.find((p) => p.field === "booking")?.message} />
      {children}
    </div>
  );
}
