import { useEffect, useRef, useState } from "react";
import { ukPlatform as uk } from "@/platform/i18n";
import { cn } from "@/ui/utils";
import "./MakerMark.css";

interface MakerMarkProps {
  className?: string;
}

export function MakerMark({ className }: MakerMarkProps) {
  const [revealed, setRevealed] = useState(false);
  const button = useRef<HTMLButtonElement>(null);

  useEffect(() => {
    if (!revealed) return;
    function outside(event: PointerEvent) {
      if (!button.current?.contains(event.target as Node)) setRevealed(false);
    }
    function escape(event: KeyboardEvent) {
      if (event.key === "Escape") setRevealed(false);
    }
    document.addEventListener("pointerdown", outside, true);
    document.addEventListener("keydown", escape);
    return () => {
      document.removeEventListener("pointerdown", outside, true);
      document.removeEventListener("keydown", escape);
    };
  }, [revealed]);

  return (
    <div className={cn("relative h-[44px] w-[44px] shrink-0", className)}>
      <button
        ref={button}
        type="button"
        className="maker-tile select-none focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary focus-visible:ring-offset-2 focus-visible:ring-offset-surface"
        aria-label={revealed ? `${uk.common.makerHideCredit} · made by Alsesd` : uk.common.makerRevealCredit}
        aria-expanded={revealed}
        onClick={() => setRevealed((prev) => !prev)}
        onBlur={() => setRevealed(false)}
      >
        <span aria-hidden="true" className="maker-initial font-serif">A.</span>
        <span lang="en" aria-hidden={!revealed} className="maker-signature">
          <span>made by</span>{" "}
          <span className="font-serif">Alsesd</span>
        </span>
      </button>
    </div>
  );
}
