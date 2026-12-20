import { useTestMode } from "./testMode";
import { DEV } from "./dev";

/** The red warning on every screen of a dev build (the sign-in page included). It cannot be closed. One slim line,
 * so it does not eat a phone's screen. */
export function DevBar() {
  const testData = useTestMode();
  if (!DEV) return null;
  return (
    <div
      role="alert"
      data-testid="dev-bar"
      className="dev-bar sticky top-0 z-40 flex items-center justify-center bg-[#982239] px-1 text-center leading-tight font-semibold text-white print:hidden"
    >
      {testData ? "⚠ DEV · лише тестові дані · вхід без пароля" : "⚠ DEV — не справжня програма"}
    </div>
  );
}
