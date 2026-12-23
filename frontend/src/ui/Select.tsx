import type { SelectHTMLAttributes } from "react";
import { cn } from "@/ui/utils";

/**
 * A native select in the look of `Input`. The 44px floor is in px, so the touch target stays when «Вигляд» makes the
 * interface smaller (`h-11` alone is 35px at 80%).
 */
export function Select({ className, ...props }: SelectHTMLAttributes<HTMLSelectElement>) {
  return (
    <select
      className={cn(
        "h-11 min-h-[44px] w-full rounded-control border border-border bg-surface px-3 text-[0.9375rem] text-text-main hover:border-text-muted/50 focus-visible:border-primary focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-primary disabled:opacity-60 aria-[invalid=true]:border-destructive",
        className,
      )}
      {...props}
    />
  );
}
