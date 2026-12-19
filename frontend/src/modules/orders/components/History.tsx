/** The order's history: who did what and when; a correction shows its reason and one line per change. */

import { uk } from "../i18n";
import type { OrderEvent } from "../types";

const t = uk.orders;

export const stamp = (unix: number) =>
  new Date(unix * 1000).toLocaleString("uk-UA", { day: "2-digit", month: "2-digit", hour: "2-digit", minute: "2-digit" });

export function History({ events }: { events: OrderEvent[] }) {
  if (events.length === 0) return null;
  return (
    <ol className="space-y-3">
      {[...events].reverse().map((e, i) => (
        <li key={i} className="border-l-2 border-border pl-3">
          <p className="text-sm text-text-main">
            <span className="font-medium">{t.historyKinds[e.kind] ?? e.kind}</span>
            {e.note && <span> · {e.note}</span>}
          </p>
          {e.lines && e.lines.length > 0 && (
            <ul className="mt-0.5 list-disc pl-5 text-sm text-text-main">
              {e.lines.map((l, j) => (
                <li key={j}>{l}</li>
              ))}
            </ul>
          )}
          <p className="text-xs text-text-muted">
            {e.user_name} · {stamp(e.at)}
          </p>
        </li>
      ))}
    </ol>
  );
}
