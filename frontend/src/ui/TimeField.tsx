import { forwardRef, useState } from "react";
import { Clock } from "lucide-react";
import { ukPlatform as uk } from "@/platform/i18n";
import { Input, type InputProps } from "@/ui/Input";
import { AnchoredPanel } from "@/ui/Popover";
import { TimeGrid, timesBetween } from "@/ui/TimeGrid";
import { cn } from "@/ui/utils";

const t = uk.timePicker;
const TIMES = timesBetween("06:00", "22:30");

/**
 * Keep digits only and insert the colon after the hours: "0930" -> "09:30". Hours that can only be one digit get their
 * zero at once: "930" -> "09:30", "9" -> "09", "25" -> "02:5".
 */
export function maskTime(raw: string): string {
  let digits = raw.replace(/\D/g, "");
  if (/^[3-9]/.test(digits) || (digits.length > 1 && Number(digits.slice(0, 2)) > 23)) digits = `0${digits}`;
  digits = digits.slice(0, 4);
  return digits.length > 2 ? `${digits.slice(0, 2)}:${digits.slice(2)}` : digits;
}

/** What an unfinished time means when the field is left: "9" -> "09:00", "09:3" -> "09:30"; anything else stays. */
export function completeTime(value: string): string {
  const m = /^(\d{1,2})(?::(\d{0,2}))?$/.exec(value);
  if (!m) return value;
  const full = `${m[1].padStart(2, "0")}:${(m[2] ?? "").padEnd(2, "0")}`;
  return isValidTime(full) ? full : value;
}

/** True for a complete 24-hour time "ГГ:ХХ". */
export function isValidTime(value: string): boolean {
  return /^([01]\d|2[0-3]):[0-5]\d$/.test(value);
}

/**
 * Time of day as 24-hour "ГГ:ХХ": typed on a numeric keypad (a bare hour is enough) or picked from a list of half hours.
 * It replaces the native time input, which shows AM/PM and different controls depending on the browser's language.
 */
export const TimeField = forwardRef<HTMLInputElement, Omit<InputProps, "type" | "value" | "onChange"> & { value: string; onChange: (value: string) => void }>(
  ({ value, onChange, onBlur, className, disabled, ...props }, ref) => {
    const [open, setOpen] = useState(false);
    return (
      <span className="relative inline-flex w-36 max-w-full">
        <Input
          ref={ref}
          type="text"
          inputMode="numeric"
          autoComplete="off"
          placeholder={t.placeholder}
          maxLength={5}
          value={value}
          disabled={disabled}
          onChange={(e) => onChange(maskTime(e.target.value))}
          onBlur={(e) => {
            const full = completeTime(value);
            if (full !== value) onChange(full);
            onBlur?.(e);
          }}
          aria-invalid={value !== "" && !isValidTime(value) ? true : undefined}
          className={cn("figure pr-11", className)}
          {...props}
        />
        {!disabled && (
          <AnchoredPanel
            open={open}
            onOpenChange={setOpen}
            title={t.title}
            className="sm:w-88"
            trigger={
              <button
                type="button"
                aria-label={props["aria-label"] ? `${t.title}: ${props["aria-label"]}` : t.title}
                className="absolute inset-y-0 right-0 grid min-h-touch w-11 min-w-touch place-items-center rounded-control text-text-muted hover:text-text-main focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-primary"
              >
                <Clock className="h-4 w-4" aria-hidden="true" />
              </button>
            }
          >
            <div className="max-h-[60dvh] overflow-y-auto sm:p-3">
              <TimeGrid
                label={t.title}
                times={TIMES}
                value={value}
                onChange={(v) => {
                  setOpen(false);
                  onChange(v);
                }}
              />
            </div>
          </AnchoredPanel>
        )}
      </span>
    );
  },
);
TimeField.displayName = "TimeField";
