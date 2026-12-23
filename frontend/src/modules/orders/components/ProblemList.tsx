/** «Щоб оформити, виправте»: every problem as a button that leads to its field (on phones also to its step). */

import type { ReactNode, Ref } from "react";
import { uk } from "../i18n";
import { goToField } from "../problems";
import type { Problem } from "../types";
import { stepOfField } from "./OrderSteps";

const t = uk.orders;

export function ProblemList({ problems, title, phone, onStep, onOpen, children, ref }: { problems: Problem[]; title: string; phone: boolean; onStep: (step: number) => void; onOpen?: (p: Problem) => void; children?: ReactNode; ref?: Ref<HTMLDivElement> }) {
  if (problems.length === 0) return null;
  return (
    <div ref={ref} role="alert" className="rounded-card border border-destructive/40 bg-destructive/5 p-4 text-sm">
      <p className="font-medium text-destructive">{title}</p>
      <ul className="mt-1 list-disc pl-5 text-text-main">
        {problems.map((p, i) => (
          <li key={i}>
            <button
              type="button"
              onClick={() => {
                if (phone) onStep(stepOfField(p.field));
                onOpen?.(p);
                goToField(p.field);
              }}
              className="min-h-touch text-left underline underline-offset-2 focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-primary"
            >
              {phone ? `${t.stepNames[stepOfField(p.field)]}: ${p.message}` : p.message}
            </button>
          </li>
        ))}
      </ul>
      {children}
    </div>
  );
}
