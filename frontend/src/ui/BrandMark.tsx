import { DEV } from "@/platform/dev/dev";

/** Periwinkle with a woven diamond centre. The nearby wordmark names the app. */
export function BrandMark({ className }: { className?: string }) {
  return (
    <img
      src={DEV ? "/static/icon-dev.svg?v=7" : "/static/favicon.svg?v=7"}
      className={className}
      style={{ borderRadius: "28%" }}
      alt=""
    />
  );
}
