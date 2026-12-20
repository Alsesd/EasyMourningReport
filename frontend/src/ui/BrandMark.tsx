import { DEV } from "@/platform/dev/dev";

/** The nearby wordmark names the app. */
export function BrandMark({ className }: { className?: string }) {
  return (
    <img
      src={DEV ? "/static/icon-dev.svg?v=7.1" : "/static/icon.svg?v=7.1"}
      className={className}
      width={40}
      height={40}
      alt=""
    />
  );
}
