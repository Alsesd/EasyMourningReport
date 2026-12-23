/**
 * Times to press, grouped by the part of the day. The working hours (08:00–17:00) are in sight; the early morning and the
 * evening are folded behind one button until something there is chosen or nothing else is free.
 */

import { useState } from "react";
import { ukPlatform as uk } from "@/platform/i18n";
import { Button } from "@/ui/Button";
import { cn } from "@/ui/utils";

const t = uk.timePicker;

type Part = "early" | "morning" | "day" | "evening";
const ORDER: Part[] = ["early", "morning", "day", "evening"];

export function partOfDay(time: string): Part {
  return time < "08:00" ? "early" : time < "12:00" ? "morning" : time < "17:00" ? "day" : "evening";
}

/** Every `step` minutes from `from` to `to`, both included. */
export function timesBetween(from: string, to: string, step = 30): string[] {
  const minutes = (s: string) => Number(s.slice(0, 2)) * 60 + Number(s.slice(3));
  const out: string[] = [];
  for (let m = minutes(from); m <= minutes(to); m += step) out.push(`${String(Math.floor(m / 60)).padStart(2, "0")}:${String(m % 60).padStart(2, "0")}`);
  return out;
}

export function TimeGrid({ times, value, onChange, labelledBy, label, disabled }: { times: string[]; value: string; onChange: (time: string) => void; labelledBy?: string; label?: string; disabled?: boolean }) {
  const [all, setAll] = useState(false);
  const parts = ORDER.map((part) => ({ part, times: times.filter((s) => partOfDay(s) === part) })).filter((p) => p.times.length > 0);
  const usual = (part: Part) => part === "morning" || part === "day";
  const open = (p: (typeof parts)[number]) => all || usual(p.part) || p.times.includes(value) || !parts.some((x) => usual(x.part));
  const hidden = parts.filter((p) => !open(p)).reduce((n, p) => n + p.times.length, 0);

  return (
    <div role="radiogroup" aria-labelledby={labelledBy} aria-label={label} className="space-y-3">
      {parts.filter(open).map((p) => (
        <div key={p.part}>
          <p className="mb-1 text-xs font-medium text-text-muted">
            {t.parts[p.part]} <span className="figure">· {p.times.length}</span>
          </p>
          <div className="grid grid-cols-4 gap-1.5 sm:grid-cols-[repeat(auto-fill,minmax(4.25rem,1fr))]">
            {p.times.map((s) => (
              <button
                key={s}
                type="button"
                role="radio"
                aria-checked={s === value}
                disabled={disabled}
                onClick={() => onChange(s)}
                className={cn(
                  "figure min-h-touch rounded-control border px-1 text-base transition-colors focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-primary",
                  s === value ? "border-primary bg-primary font-semibold text-primary-fg" : "border-border bg-surface text-text-main hover:border-text-muted/50",
                )}
              >
                {s}
              </button>
            ))}
          </div>
        </div>
      ))}
      {hidden > 0 && (
        <Button type="button" variant="ghost" size="sm" className="-ml-3" disabled={disabled} onClick={() => setAll(true)}>
          {t.other(hidden)}
        </Button>
      )}
    </div>
  );
}
