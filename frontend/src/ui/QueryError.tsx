import { ukPlatform as uk } from "@/platform/i18n";
import { Button } from "@/ui/Button";
import { cn } from "@/ui/utils";

/**
 * A failed load, said as such (never as an empty list or an endless «Завантаження…»), with a retry.
 * The message is the error's own (the API client gives Ukrainian text), else the fallback.
 */
export function QueryError({
  error,
  onRetry,
  fallback = uk.common.loadError,
  retryLabel = uk.common.retry,
  className,
}: {
  error: unknown;
  onRetry: () => void;
  fallback?: string;
  retryLabel?: string;
  className?: string;
}) {
  const message = error instanceof Error && error.message ? error.message : fallback;
  return (
    <div role="alert" className={cn("flex flex-wrap items-center justify-between gap-3 py-4 text-sm text-destructive", className)}>
      <p className="min-w-0 flex-1">{message}</p>
      <Button type="button" variant="outline" onClick={onRetry}>
        {retryLabel}
      </Button>
    </div>
  );
}
