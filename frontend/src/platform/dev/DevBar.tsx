import { useEffect, useState } from "react";
import { DEV } from "./dev";

/** The red warning on every screen of a dev build (the sign-in page included). It cannot be closed. One slim line,
 * so it does not eat a phone's screen. */
export function DevBar() {
  const [testData, setTestData] = useState(false);
  useEffect(() => {
    if (!DEV) return;
    fetch("/healthz")
      .then((r) => (r.ok ? r.json() : null))
      .then((b: { test_data?: string } | null) => setTestData(b?.test_data === "1"))
      .catch(() => {});
  }, []);
  if (!DEV) return null;
  return (
    <div
      role="alert"
      data-testid="dev-bar"
      className="sticky top-0 z-[1000] w-full truncate border-b-2 border-black px-3 py-1 text-center text-xs font-semibold text-white print:hidden"
      style={{
        background: "repeating-linear-gradient(-45deg, #c8102e 0 18px, #a50d26 18px 36px)",
      }}
    >
      {testData ? "⚠ DEV · лише тестові дані · вхід без пароля" : "⚠ DEV — не справжня програма"}
    </div>
  );
}
