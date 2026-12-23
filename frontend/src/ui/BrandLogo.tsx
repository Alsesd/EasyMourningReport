import { useEffect, useRef, useState, type DragEvent, type MouseEvent, type ReactNode, type PointerEvent as ReactPointerEvent } from "react";
import { Link } from "react-router-dom";
import { ukPlatform as uk } from "@/platform/i18n";
import { cn } from "@/ui/utils";
import "./BrandLogo.css";

/** How long the logo must be held, still, to turn over into the maker tile. */
export const LONG_PRESS_MS = 550;
/** An untouched tile turns back into the logo after this long. */
export const TILE_IDLE_MS = 6000;
/** The unfolded credit folds away after this long. */
export const CREDIT_MS = 3000;
/** Three taps count as one gesture only while each follows the last within this time. */
export const TAP_GAP_MS = 600;
/** A press that moves further than this (a scroll, a drag) is not a long press. */
const MOVE_SLOP_PX = 10;

type Face = "logo" | "tile" | "credit";

interface BrandLogoProps {
  /** The app's mark, shown in the slot. */
  logo: ReactNode;
  /** The product name and anything else that goes with the mark. */
  children: ReactNode;
  /** Where a plain click goes. Without it (the sign-in page) the logo leads nowhere. */
  to?: string;
  className?: string;
  /** Size of the mark's slot; the maker tile takes the same place. */
  slotClassName?: string;
}

/**
 * The app's logo and name. A click goes to the start page. Hidden in it is the maker's credit: a long press turns
 * the logo over into the A. tile (and goes nowhere), three quick taps on the tile unfold «made by Alsesd», which
 * folds away three seconds later. An untouched tile turns back after six seconds; Escape or a press elsewhere turns
 * it back at once. Scrolling, a cancelled gesture, a second finger, a right click and ordinary clicks reveal nothing.
 */
export function BrandLogo({ logo, children, to, className, slotClassName }: BrandLogoProps) {
  const [face, setFace] = useState<Face>("logo");
  // Each tap on the tile restarts its timer.
  const [tick, setTick] = useState(0);
  const press = useRef<{ id: number; x: number; y: number; timer: number } | null>(null);
  const taps = useRef<{ count: number; last: number }>({ count: 0, last: 0 });
  const tile = useRef<HTMLButtonElement>(null);

  const cancelPress = () => {
    if (press.current) window.clearTimeout(press.current.timer);
    press.current = null;
  };
  useEffect(() => cancelPress, []);

  // The tile and the credit turn back on their own, on Escape and on a press anywhere else.
  useEffect(() => {
    if (face === "logo") return;
    const timer = window.setTimeout(() => setFace("logo"), face === "credit" ? CREDIT_MS : TILE_IDLE_MS);
    const outside = (event: PointerEvent) => {
      if (!tile.current?.contains(event.target as Node)) setFace("logo");
    };
    const escape = (event: KeyboardEvent) => {
      if (event.key === "Escape") setFace("logo");
    };
    document.addEventListener("pointerdown", outside, true);
    document.addEventListener("keydown", escape);
    return () => {
      window.clearTimeout(timer);
      document.removeEventListener("pointerdown", outside, true);
      document.removeEventListener("keydown", escape);
    };
  }, [face, tick]);

  const onPointerDown = (event: ReactPointerEvent) => {
    // A second finger, a right or middle button, or a pen's barrel button is never the gesture.
    if (press.current || !event.isPrimary || event.button !== 0) {
      cancelPress();
      return;
    }
    const timer = window.setTimeout(() => {
      press.current = null;
      taps.current = { count: 0, last: 0 };
      setFace("tile");
    }, LONG_PRESS_MS);
    press.current = { id: event.pointerId, x: event.clientX, y: event.clientY, timer };
  };
  const onPointerMove = (event: ReactPointerEvent) => {
    const p = press.current;
    if (p && p.id === event.pointerId && Math.hypot(event.clientX - p.x, event.clientY - p.y) > MOVE_SLOP_PX) cancelPress();
  };

  const onTileClick = () => {
    const now = Date.now();
    const t = taps.current;
    t.count = now - t.last <= TAP_GAP_MS ? t.count + 1 : 1;
    t.last = now;
    if (t.count >= 3) {
      t.count = 0;
      setFace("credit");
    } else {
      setTick((n) => n + 1);
    }
  };

  const slot = (
    <span className={cn("brand-logo-slot relative grid shrink-0 place-items-center", slotClassName)} data-face={face}>
      {face === "logo" ? (
        logo
      ) : (
        <button
          ref={tile}
          type="button"
          className="maker-tile select-none focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-primary focus-visible:ring-offset-2 focus-visible:ring-offset-surface"
          aria-label={face === "credit" ? `${uk.common.makerHideCredit} · made by Alsesd` : uk.common.makerRevealCredit}
          aria-expanded={face === "credit"}
          onClick={onTileClick}
          data-testid="maker-tile"
        >
          <span aria-hidden="true" className="maker-initial font-serif">A.</span>
          <span lang="en" aria-hidden={face !== "credit"} className="maker-signature">
            <span>made by</span> <span className="font-serif">Alsesd</span>
          </span>
        </button>
      )}
    </span>
  );
  const name = (
    <span className={cn("brand-logo-name min-w-0", face === "credit" && "brand-logo-name-hidden")} aria-hidden={face === "credit" || undefined}>
      {children}
    </span>
  );
  const gesture = {
    onPointerDown,
    onPointerMove,
    onPointerUp: cancelPress,
    onPointerCancel: cancelPress,
    onPointerLeave: cancelPress,
    // While a long press is under way the phone's own menu (copy image, open link) must not open.
    onContextMenu: (event: MouseEvent) => {
      if (press.current) event.preventDefault();
    },
    onDragStart: (event: DragEvent) => event.preventDefault(),
  };

  if (face !== "logo") {
    return (
      <div className={cn("brand-logo", className)} data-testid="brand-home">
        {slot}
        {name}
      </div>
    );
  }
  return to ? (
    <Link to={to} className={cn("brand-logo", className)} data-testid="brand-home" {...gesture}>
      {slot}
      {name}
    </Link>
  ) : (
    <div className={cn("brand-logo", className)} data-testid="brand-home" {...gesture}>
      {slot}
      {name}
    </div>
  );
}
