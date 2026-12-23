/**
 * The phone's four-step order form: which step a problem belongs to, and the indicator on top
 * («Крок 2 з 4 · Обряд і транспорт» with four tappable segments). On wider screens the form is one page.
 */

import { cn } from "@/ui/utils";
import { uk } from "../i18n";
import type { Problem } from "../types";

const t = uk.orders;

export const STEP_COUNT = 4;

/** The step that holds a problem's field: 0 Хто (with the provider and the contract number), 1 Обряд і транспорт, 2 Товари й послуги, 3 Договір і оплата. */
export function stepOfField(field: string): number {
  if (field.startsWith("booking") || field === "service_date") return 1;
  if (field.startsWith("items")) return 2;
  if (["details.customer", "details.contact", "details.contract_no", "details.provider_id"].includes(field) || !field.startsWith("details")) return 0;
  return 3;
}

export function stepsWithProblems(problems: Problem[]): boolean[] {
  const flags = Array<boolean>(STEP_COUNT).fill(false);
  for (const p of problems) flags[stepOfField(p.field)] = true;
  return flags;
}

export function StepIndicator({ step, flagged, onGo }: { step: number; flagged: boolean[]; onGo: (step: number) => void }) {
  return (
    <div className="sm:hidden">
      <p className="text-sm font-semibold text-text-main" aria-live="polite">
        {t.stepOf(step + 1, t.stepNames[step])}
      </p>
      <nav aria-label={t.stepsLabel} className="-mx-1 flex">
        {t.stepNames.map((name, i) => (
          <button
            key={name}
            type="button"
            onClick={() => onGo(i)}
            aria-current={i === step ? "step" : undefined}
            aria-label={flagged[i] ? `${t.stepGo(i + 1, name)} (${t.stepHasProblems})` : t.stepGo(i + 1, name)}
            className="group flex min-h-touch flex-1 items-center px-1 focus-visible:outline-hidden"
          >
            <span
              className={cn(
                "block h-1.5 w-full rounded-full transition-colors group-focus-visible:ring-2 group-focus-visible:ring-primary group-focus-visible:ring-offset-2 group-focus-visible:ring-offset-page",
                flagged[i] ? "bg-destructive" : i <= step ? "bg-primary" : "bg-border",
                i === step && "h-2.5",
              )}
            />
          </button>
        ))}
      </nav>
    </div>
  );
}
