/** A titled card section of the order page. */

import type { ReactNode } from "react";

export function Section({ id, title, hint, children }: { id: string; title: string; hint?: string; children: ReactNode }) {
  return (
    <section aria-labelledby={`${id}-title`} className="space-y-4 rounded-card border border-border bg-surface p-4 sm:p-5">
      <div>
        <h2 id={`${id}-title`} className="font-serif text-lg font-semibold text-text-main">
          {title}
        </h2>
        {hint && <p className="mt-1 text-sm text-text-muted">{hint}</p>}
      </div>
      {children}
    </section>
  );
}
