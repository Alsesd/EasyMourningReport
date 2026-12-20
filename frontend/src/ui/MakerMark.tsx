import { useState, useRef, useEffect } from "react";
import { ukPlatform as uk } from "@/platform/i18n";
import { cn } from "@/ui/utils";

interface MakerMarkProps {
  className?: string;
  above?: boolean;
}

export function MakerMark({ className, above }: MakerMarkProps) {
  const [revealed, setRevealed] = useState(false);
  const containerRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    function handleClickOutside(event: MouseEvent) {
      if (containerRef.current && !containerRef.current.contains(event.target as Node)) {
        setRevealed(false);
      }
    }
    function handleKeyDown(event: KeyboardEvent) {
      if (event.key === "Escape") {
        setRevealed(false);
      }
    }
    document.addEventListener("mousedown", handleClickOutside);
    document.addEventListener("keydown", handleKeyDown);
    return () => {
      document.removeEventListener("mousedown", handleClickOutside);
      document.removeEventListener("keydown", handleKeyDown);
    };
  }, []);

  return (
    <div
      ref={containerRef}
      className={cn(
        "relative inline-flex items-center select-none",
        className
      )}
    >
      <button
        type="button"
        className={cn(
          "inline-flex h-[44px] w-[44px] items-center justify-center rounded-full font-serif text-sm font-semibold italic transition-colors",
          revealed ? "bg-primary text-primary-fg" : "text-text-muted hover:bg-surface-raised hover:text-primary",
        )}
        aria-label={revealed ? uk.common.makerHideCredit : uk.common.makerRevealCredit}
        aria-expanded={revealed}
        onClick={() => setRevealed((prev) => !prev)}
      >
        A.
      </button>

      <span
        className={cn(
          "absolute right-0 z-50 inline-flex items-baseline gap-1.5 whitespace-nowrap rounded-control border border-border bg-surface px-3 py-2 shadow-overlay",
          above ? "bottom-full mb-1" : "top-full mt-1",
          !revealed && "hidden"
        )}
      >
        <span lang="en" className="text-xs text-text-muted">
          made by
        </span>
        <span lang="en" className="font-serif text-sm font-semibold italic text-primary">
          Alsesd
        </span>
      </span>
    </div>
  );
}
