/**
 * «Коригування» of a placed order: the same fields as a draft. On phones the same four steps with one bottom bar
 * (the app's navigation is hidden meanwhile); on wider screens one page with a sticky bar.
 */

import { useState } from "react";
import { useHideBottomNav } from "@/platform/shell/bottomNav";
import { Button } from "@/ui/Button";
import { Notice, type NoticeMessage } from "@/ui/Notice";
import { useIsWide } from "@/ui/useMediaQuery";
import { cn } from "@/ui/utils";
import { sums, type OrderForm } from "../draft";
import { formatCurrency, uk } from "../i18n";
import type { Availability, Catalog, Problem } from "../types";
import { OrderFields } from "./OrderFields";
import { ProblemList } from "./ProblemList";
import { ProviderRow } from "./Provider";
import { STEP_COUNT, StepIndicator, stepsWithProblems } from "./OrderSteps";

const t = uk.orders;

type Props = {
  form: OrderForm;
  update: (change: (f: OrderForm) => OrderForm) => void;
  catalog: Catalog | undefined;
  availability: Availability | undefined;
  problems: Problem[];
  /** Why the order changes; null when only what is missing is added. */
  reason: string | null;
  notice: NoticeMessage | null;
  onDismiss: () => void;
  busy: boolean;
  onSave: () => void;
  onCancel: () => void;
  /** The step a phone opens at (booking again starts at the transport). */
  firstStep?: number;
};

export function CorrectionEditor({ form, update, catalog, availability, problems, reason, notice, onDismiss, busy, onSave, onCancel, firstStep = 0 }: Props) {
  const phone = !useIsWide();
  useHideBottomNav(phone);
  const [step, setStep] = useState(firstStep);
  const goStep = (i: number) => {
    setStep(Math.max(0, Math.min(STEP_COUNT - 1, i)));
    window.scrollTo?.({ top: 0 });
  };
  const total = sums(form.lines);
  const save = reason === null ? uk.common.save : t.saveCorrection;

  return (
    <div className={cn("space-y-6", phone ? "pb-36" : "pb-28")}>
      <div role="status" className="rounded-card border border-attention/40 bg-attention-soft p-4 text-sm font-medium text-attention">
        {reason === null ? t.fillBanner : t.correctionBanner(reason)}
      </div>
      <Notice message={notice} onDismiss={onDismiss} dismissLabel={uk.common.close} />
      <ProviderRow form={form} update={update} providers={catalog?.providers ?? []} tagOnly={phone && step > 0} />
      <StepIndicator step={step} flagged={stepsWithProblems(problems)} onGo={goStep} />
      <OrderFields step={phone ? step : undefined} form={form} update={update} catalog={catalog} availability={availability} problems={problems} placed />

      <ProblemList problems={problems} title={t.correctionProblems} phone={phone} onStep={goStep} />

      {phone ? (
        <>
          {step === STEP_COUNT - 1 && (
            <Button type="button" variant="outline" className="w-full" onClick={onCancel} disabled={busy}>
              {t.cancelCorrection}
            </Button>
          )}
          <div className="fixed inset-x-0 bottom-0 z-40 border-t border-border bg-page px-4 pb-[max(0.5rem,env(safe-area-inset-bottom))] pt-2">
            <p className="figure text-sm font-semibold text-text-main">
              {t.total}: {formatCurrency(total.total)}
            </p>
            <div className="mt-1 flex gap-2">
              {step > 0 && (
                <Button type="button" variant="outline" size="lg" className="flex-1" onClick={() => goStep(step - 1)}>
                  {t.prev}
                </Button>
              )}
              {step < STEP_COUNT - 1 ? (
                <Button type="button" size="lg" className="flex-2" onClick={() => goStep(step + 1)}>
                  {t.next}
                </Button>
              ) : (
                <Button type="button" size="lg" className="flex-2" onClick={onSave} isLoading={busy}>
                  {save}
                </Button>
              )}
            </div>
          </div>
        </>
      ) : (
        <div className="sticky bottom-0 z-10 -mx-4 flex flex-wrap items-center gap-3 border-t border-border bg-page/95 px-4 py-3 backdrop-blur sm:mx-0 sm:rounded-card sm:border">
          <p className="figure min-w-0 flex-1 text-sm font-semibold text-text-main">
            {t.total}: {formatCurrency(total.total)}
          </p>
          <Button type="button" variant="ghost" onClick={onCancel} disabled={busy}>
            {t.cancelCorrection}
          </Button>
          <Button type="button" size="lg" onClick={onSave} isLoading={busy}>
            {save}
          </Button>
        </div>
      )}
    </div>
  );
}
