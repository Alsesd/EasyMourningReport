import { useEffect, useState } from "react";
import { BETA } from "./beta";

/** The red warning on every screen of a beta build (the sign-in page included). It cannot be closed. */
export function BetaBar() {
  const [copyAt, setCopyAt] = useState("");
  useEffect(() => {
    if (!BETA) return;
    fetch("/healthz")
      .then((r) => (r.ok ? r.json() : null))
      .then((b: { beta_copy_at?: string } | null) => setCopyAt(b?.beta_copy_at ?? ""))
      .catch(() => {});
  }, []);
  if (!BETA) return null;
  return (
    <div
      role="alert"
      data-testid="beta-bar"
      className="sticky top-0 z-[1000] w-full border-b-4 border-black px-3 py-2 text-center text-sm font-semibold leading-snug text-white"
      style={{ background: "repeating-linear-gradient(-45deg, #c8102e 0 18px, #a50d26 18px 36px)" }}
    >
      ⚠ БЕТА — ТЕСТОВА КОПІЯ. Це не справжня програма
      {copyAt ? `: дані скопійовано з робочої бази ${copyAt}` : ""}. Усі зміни буде видалено, у робочу програму нічого не
      потрапляє.
    </div>
  );
}
