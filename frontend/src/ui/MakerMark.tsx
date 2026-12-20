import { useRef, useState } from "react";
import { ukPlatform as uk } from "@/platform/i18n";
import { BrandMark } from "./BrandMark";

export function MakerMark({ className }: { className?: string }) {
  const [revealed, setRevealed] = useState(false);
  const taps = useRef({ count: 0, start: 0 });

  function reset() {
    taps.current.count = 0;
    setRevealed(false);
  }

  function activate() {
    if (revealed) return reset();
    const now = performance.now();
    const sequence = taps.current;
    if (!sequence.count || now - sequence.start > 1500) {
      sequence.start = now;
      sequence.count = 0;
    }
    if (++sequence.count === 3) setRevealed(true);
  }

  return (
    <div className="relative inline-flex shrink-0">
      <button
        type="button"
        className="inline-flex min-h-11 min-w-11 touch-manipulation items-center justify-center rounded-control focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
        aria-label={revealed ? uk.common.makerHideCredit : uk.common.makerRevealCredit}
        aria-expanded={revealed}
        onClick={activate}
        onBlur={reset}
        onKeyDown={(event) => {
          if (event.key === "Escape") reset();
          if (event.repeat && (event.key === "Enter" || event.key === " ")) event.preventDefault();
        }}
      >
        <BrandMark className={className} />
      </button>
      {revealed && (
        <span role="status" lang="en" className="absolute left-0 top-full z-50 mt-1 whitespace-nowrap rounded-control border border-border bg-surface px-3 py-2 text-xs text-text-muted shadow-overlay">
          made by <span className="font-serif text-sm font-semibold italic text-primary">Alsesd</span>
        </span>
      )}
    </div>
  );
}
