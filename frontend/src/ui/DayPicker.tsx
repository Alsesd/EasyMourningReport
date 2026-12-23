import { useState } from "react";
import { CalendarDays, ChevronDown, ChevronLeft, ChevronRight } from "lucide-react";
import { useToday } from "@/platform/businessDay";
import { formatDayReadable, formatDayShort, shiftDay, ukPlatform as uk } from "@/platform/i18n";
import { Button } from "@/ui/Button";
import { Calendar } from "@/ui/Calendar";
import { AnchoredPanel } from "@/ui/Popover";
import { dayParts, isDay } from "@/ui/days";
import { useDayStrip } from "@/ui/useDayStrip";
import { useMediaQuery } from "@/ui/useMediaQuery";
import { cn } from "@/ui/utils";

const t = uk.dayPicker;

/** How many near days the strip offers. */
export const STRIP_DAYS = 14;

/** The strip's first day: today while the chosen day is within reach, else a few days before the chosen one. */
export function stripStart(value: string, today: string): string {
  return !isDay(value) || (value >= today && value < shiftDay(today, STRIP_DAYS)) ? today : shiftDay(value, -3);
}

/**
 * Day selector in Ukrainian, in place of the native date input (which renders in the browser's language). A button with
 * the chosen day opens a calendar; the arrows step one day.
 *
 * `strip` puts the next two weeks in sight instead, one press each, with the calendar at the end for any other day: for
 * a day that is usually near and whose weekday matters (a funeral). `marks` shows a count under a day.
 */
export function DayPicker({
  value,
  onChange,
  labels,
  className,
  compact,
  strip,
  start,
  marks,
}: {
  value: string;
  onChange: (day: string) => void;
  labels: { previous: string; next: string; day: string; today?: string };
  className?: string;
  /** Only the day, without the arrows and the "today" button (inside forms). */
  compact?: boolean;
  strip?: boolean;
  /** The strip's first day, when the caller loads data for the same days. */
  start?: string;
  marks?: Map<string, number>;
}) {
  const today = useToday();
  const [open, setOpen] = useState(false);
  // Phones get the short form, so the label with «сьогодні» fits between the arrows.
  const wide = useMediaQuery("(min-width: 480px)");
  const format = wide ? formatDayReadable : formatDayShort;
  const from = start ?? stripStart(value, today);
  const list = useDayStrip<HTMLOListElement>(value, from);
  const shown = isDay(value) ? format(value) : t.none;

  const calendar = (trigger: React.ReactNode, align: "start" | "end") => (
    <AnchoredPanel open={open} onOpenChange={setOpen} trigger={trigger} title={labels.day} align={align} className="sm:w-88">
      <div className="min-h-0 overflow-y-auto sm:p-3">
        <Calendar
          value={value}
          today={today}
          quick={!strip}
          onPick={(day) => {
            setOpen(false);
            onChange(day);
          }}
        />
      </div>
    </AnchoredPanel>
  );

  if (strip) {
    return (
      <div className={cn("flex items-stretch gap-1.5", className)}>
        <ol ref={list} aria-label={labels.day} className="flex min-w-0 flex-1 gap-1.5 overflow-x-auto pb-1 scrollbar-thin">
          {Array.from({ length: STRIP_DAYS }, (_, i) => shiftDay(from, i)).map((day) => {
            const p = dayParts(day);
            const on = day === value;
            const n = marks?.get(day) ?? 0;
            return (
              <li key={day} className="min-w-13 flex-1">
                <button
                  type="button"
                  aria-pressed={on}
                  aria-current={day === today ? "date" : undefined}
                  aria-label={n ? `${formatDayReadable(day)}, ${n}` : formatDayReadable(day)}
                  onClick={() => onChange(day)}
                  className={cn(
                    "flex min-h-touch w-full flex-col items-center rounded-control border px-1 py-1.5 transition-colors focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-primary",
                    on ? "border-primary bg-primary text-primary-fg" : day === today ? "border-primary bg-surface text-text-main" : "border-border bg-surface text-text-main hover:bg-surface-raised",
                  )}
                >
                  <span className={cn("text-xs uppercase", !on && (p.weekend ? "text-destructive" : "text-text-muted"))}>{p.weekday}</span>
                  <span className="figure text-lg font-semibold leading-tight">{p.day}</span>
                  <span className={cn("text-xs leading-none", !on && "text-text-muted")}>{p.month}</span>
                  {marks && <span className={cn("figure mt-1 h-4 text-xs font-semibold leading-4", !on && "text-primary")}>{n || ""}</span>}
                </button>
              </li>
            );
          })}
        </ol>
        {calendar(
          <Button type="button" variant="outline" className="mb-1 h-auto w-13 shrink-0 flex-col gap-1 px-1 text-xs font-medium" aria-label={t.otherDay}>
            <CalendarDays className="h-5 w-5" aria-hidden="true" />
            {t.other}
          </Button>,
          "end",
        )}
      </div>
    );
  }

  return (
    <div className={cn("flex flex-wrap items-center gap-2", className)}>
      <div className="flex min-w-0 flex-[1_1_16rem] items-center gap-2">
        {!compact && (
          <Button variant="outline" size="icon" className="h-11 w-11 shrink-0" onClick={() => onChange(shiftDay(value, -1))} aria-label={labels.previous}>
            <ChevronLeft className="h-5 w-5" aria-hidden="true" />
          </Button>
        )}
        {calendar(
          <Button type="button" variant="outline" className="min-w-0 flex-1 justify-between px-3 text-[0.9375rem] font-medium" aria-label={`${labels.day}: ${shown}`}>
            <span className="truncate">
              {shown}
              {value === today ? ` · ${t.todayMark}` : ""}
            </span>
            <ChevronDown className="h-4 w-4 shrink-0 text-text-muted" aria-hidden="true" />
          </Button>,
          "start",
        )}
        {!compact && (
          <Button variant="outline" size="icon" className="h-11 w-11 shrink-0" onClick={() => onChange(shiftDay(value, 1))} aria-label={labels.next}>
            <ChevronRight className="h-5 w-5" aria-hidden="true" />
          </Button>
        )}
      </div>
      {!compact && labels.today && value !== today && (
        <Button variant="outline" className="min-h-touch" onClick={() => onChange(today)}>
          {labels.today}
        </Button>
      )}
    </div>
  );
}
