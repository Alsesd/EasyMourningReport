/**
 * A month to choose a day from: weeks from Monday, today outlined, quick days (today, tomorrow, the day after) and a
 * field to type the day («8.11»). Arrow keys move by a day or a week, Page Up/Down by a month.
 */

import { useEffect, useRef, useState } from "react";
import { ChevronLeft, ChevronRight } from "lucide-react";
import { formatDayReadable, formatPeriodReadable, shiftDay, shiftPeriod, ukPlatform as uk } from "@/platform/i18n";
import { Button } from "@/ui/Button";
import { Input } from "@/ui/Input";
import { WEEKDAYS, isDay, monthWeeks, parseDay } from "@/ui/days";
import { cn } from "@/ui/utils";

const t = uk.dayPicker;

export function Calendar({ value, today, onPick, quick = true }: { value: string; today: string; onPick: (day: string) => void; quick?: boolean }) {
  const [cursor, setCursor] = useState(isDay(value) ? value : today);
  const [typed, setTyped] = useState("");
  const [bad, setBad] = useState(false);
  const month = cursor.slice(0, 7);
  const grid = useRef<HTMLTableElement>(null);
  const moved = useRef(false);
  useEffect(() => {
    if (moved.current) grid.current?.querySelector<HTMLElement>(`[data-day="${cursor}"]`)?.focus();
    moved.current = false;
  }, [cursor]);

  const toMonth = (delta: number) => {
    const next = shiftPeriod(month, delta);
    // The same day of the month, or its last one.
    const last = shiftDay(`${shiftPeriod(next, 1)}-01`, -1);
    const same = `${next}-${cursor.slice(8)}`;
    setCursor(same > last ? last : same);
  };
  const onKeyDown = (e: React.KeyboardEvent) => {
    const steps: Record<string, number> = { ArrowLeft: -1, ArrowRight: 1, ArrowUp: -7, ArrowDown: 7 };
    if (e.key in steps) {
      e.preventDefault();
      moved.current = true;
      setCursor(shiftDay(cursor, steps[e.key]));
    } else if (e.key === "PageUp" || e.key === "PageDown") {
      e.preventDefault();
      moved.current = true;
      toMonth(e.key === "PageUp" ? -1 : 1);
    }
  };

  return (
    <div className="space-y-3">
      {quick && <div className="grid grid-cols-3 gap-1.5">
        {[0, 1, 2].map((d) => (
          <Button key={d} type="button" variant="outline" className="px-1" aria-pressed={value === shiftDay(today, d)} onClick={() => onPick(shiftDay(today, d))}>
            {t.quick[d]}
          </Button>
        ))}
      </div>}
      <div className="flex items-center justify-between">
        <Button type="button" variant="ghost" size="icon" onClick={() => toMonth(-1)} aria-label={t.previousMonth}>
          <ChevronLeft className="h-5 w-5" aria-hidden="true" />
        </Button>
        <p className="font-semibold text-text-main first-letter:uppercase" aria-live="polite">
          {formatPeriodReadable(month)}
        </p>
        <Button type="button" variant="ghost" size="icon" onClick={() => toMonth(1)} aria-label={t.nextMonth}>
          <ChevronRight className="h-5 w-5" aria-hidden="true" />
        </Button>
      </div>
      <table ref={grid} role="grid" aria-label={formatPeriodReadable(month)} className="w-full table-fixed border-separate border-spacing-0.5" onKeyDown={onKeyDown}>
        <thead>
          <tr>
            {WEEKDAYS.map((w, i) => (
              <th key={w} scope="col" className={cn("pb-1 text-center text-xs font-medium", i > 4 ? "text-destructive" : "text-text-muted")}>
                {w}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {monthWeeks(month).map((week) => (
            <tr key={week[0]}>
              {week.map((day) => {
                const on = day === value;
                return (
                  <td key={day} role="gridcell" aria-selected={on} className="p-0">
                    <button
                      type="button"
                      data-day={day}
                      tabIndex={day === cursor ? 0 : -1}
                      aria-label={formatDayReadable(day)}
                      aria-current={day === today ? "date" : undefined}
                      onClick={() => onPick(day)}
                      className={cn(
                        "figure grid min-h-touch w-full pointer-fine:min-h-9 place-items-center rounded-control border text-base transition-colors focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-primary",
                        on ? "border-primary bg-primary font-semibold text-primary-fg" : day === today ? "border-primary text-text-main" : "border-transparent hover:bg-surface-raised",
                        !on && (day.slice(0, 7) !== month ? "text-text-muted/70" : day < today ? "text-text-muted" : "text-text-main"),
                      )}
                    >
                      {Number(day.slice(8))}
                    </button>
                  </td>
                );
              })}
            </tr>
          ))}
        </tbody>
      </table>
      {/* Not a form: the picker is often inside one already. */}
      <div className="flex gap-2">
        <Input
          inputMode="decimal"
          autoComplete="off"
          aria-label={t.type}
          placeholder={t.typePlaceholder}
          value={typed}
          maxLength={10}
          aria-invalid={bad || undefined}
          onChange={(e) => {
            setTyped(e.target.value);
            setBad(false);
          }}
          onKeyDown={(e) => {
            if (e.key !== "Enter") return;
            e.preventDefault();
            submit();
          }}
        />
        <Button type="button" variant="secondary" disabled={!typed.trim()} onClick={() => submit()}>
          {t.go}
        </Button>
      </div>
      {bad && (
        <p role="alert" className="text-sm text-destructive">
          {t.badDay}
        </p>
      )}
    </div>
  );

  function submit() {
    const day = parseDay(typed, today);
    if (day) onPick(day);
    else setBad(true);
  }
}
