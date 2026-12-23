/**
 * The hold button right under the pickers: idle «Забронювати на 20 хв» with its hint; held with the end time, a live
 * countdown, «Продовжити ще на 20 хв» and «Зняти бронь»; expired with when it ended.
 */

import { useEffect, useState } from "react";
import { CalendarClock, Lock, LockOpen, Timer } from "lucide-react";
import { Button } from "@/ui/Button";
import { cn } from "@/ui/utils";
import { uk } from "../i18n";

const t = uk.orders;

/** The desk is warned this long before the reserved hall and car go back to everyone. */
const WARN_SECONDS = 120;

export const clock = (unix: number) => new Date(unix * 1000).toLocaleTimeString("uk-UA", { hour: "2-digit", minute: "2-digit" });

export function mmss(seconds: number): string {
  const s = Math.max(0, Math.floor(seconds));
  return `${String(Math.floor(s / 60)).padStart(2, "0")}:${String(s % 60).padStart(2, "0")}`;
}

export function HoldBar({
  holdUntil,
  holdable,
  busy,
  error,
  onHold,
  onRelease,
  reserved,
  onReserve,
  now: fixedNow,
}: {
  /** Unix seconds of the live hold (null: none). */
  holdUntil: number | null;
  holdable: boolean;
  busy: boolean;
  error?: string | null;
  onHold: () => void;
  onRelease: () => void;
  /** The slot is booked ahead: what it is («10:00–11:00, Зал №2»), and whether a hall is really kept. */
  reserved?: { what: string; hall: boolean } | null;
  /** Offers to keep the hall to the end of the service date (unset: no ritual time is chosen). */
  onReserve?: () => void;
  /** Tests pass a clock. */
  now?: () => number;
}) {
  const nowSec = () => (fixedNow ? fixedNow() : Date.now() / 1000);
  const [now, setNow] = useState(nowSec);
  // The last hold seen, so an expiry can say when it ended (a release or a dropped hold clears it).
  const [last, setLast] = useState<number | null>(holdUntil);
  useEffect(() => setLast(holdUntil), [holdUntil]);
  useEffect(() => {
    if (!last) return;
    setNow(nowSec());
    const id = setInterval(() => setNow(nowSec()), 1000);
    return () => clearInterval(id);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [last]);

  if (reserved) {
    return (
      <div className="space-y-2 rounded-card border border-primary/40 bg-primary-soft p-4" aria-live="polite">
        <p className="flex items-center gap-2 font-medium text-primary">
          <CalendarClock className="h-4 w-4 shrink-0" aria-hidden="true" />
          {t.reservedTill(reserved.what)}
        </p>
        <p className="text-sm text-text-muted">{reserved.hall ? t.reservedHint : t.reservedNoHallHint}</p>
        <Button type="button" variant="ghost" className="-ml-3" onClick={onRelease} disabled={busy}>
          <LockOpen className="h-4 w-4" aria-hidden="true" />
          {t.release}
        </Button>
        {error && (
          <p role="alert" className="text-sm text-destructive">
            {error}
          </p>
        )}
      </div>
    );
  }

  const live = last !== null && last > now;
  const ending = live && last - now <= WARN_SECONDS;
  const expired = last !== null && !live;

  return (
    <div className={cn("space-y-2 rounded-card border p-4", ending ? "border-attention/50 bg-attention-soft" : live ? "border-primary/40 bg-primary-soft" : "border-dashed border-border")} aria-live="polite">
      {live ? (
        <>
          <p className="flex flex-wrap items-center gap-x-3 gap-y-1 font-medium text-primary">
            <Lock className="h-4 w-4" aria-hidden="true" />
            {t.heldTill(clock(last))}
            <span aria-live="off" className="figure inline-flex items-center gap-1 text-sm font-normal text-text-muted">
              <Timer className="h-4 w-4" aria-hidden="true" />
              {t.holdLeft(mmss(last - now))}
            </span>
          </p>
          {ending ? (
            <p role="alert" className="text-sm font-medium text-attention">
              {t.holdEnding}
            </p>
          ) : (
            <p className="text-sm text-text-muted">{t.heldHint(clock(last))}</p>
          )}
          <div className="flex flex-wrap gap-2">
            <Button type="button" variant="primary" onClick={onHold} isLoading={busy} disabled={!holdable}>
              {t.extend}
            </Button>
            <Button type="button" variant="ghost" onClick={onRelease} disabled={busy}>
              <LockOpen className="h-4 w-4" aria-hidden="true" />
              {t.release}
            </Button>
          </div>
        </>
      ) : (
        <>
          {expired && <p className="text-sm font-medium text-attention">{t.holdExpired(clock(last))}</p>}
          <Button type="button" variant="secondary" onClick={onHold} isLoading={busy} disabled={!holdable}>
            <Lock className="h-4 w-4" aria-hidden="true" />
            {t.holdButton}
          </Button>
          <p className="text-sm text-text-muted">{holdable ? t.holdHint : t.holdNeedsChoice}</p>
        </>
      )}
      {onReserve && (
        <>
          <Button type="button" variant="secondary" onClick={onReserve} disabled={busy}>
            <CalendarClock className="h-4 w-4" aria-hidden="true" />
            {t.reserveButton}
          </Button>
          <p className="text-sm text-text-muted">{t.reserveHint}</p>
        </>
      )}
      {error && (
        <p role="alert" className="text-sm text-destructive">
          {error}
        </p>
      )}
    </div>
  );
}
