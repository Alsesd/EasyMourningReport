/**
 * A draft at the desk: the form autosaves, the hold button reserves the chosen place and cars for 20 minutes,
 * «Готово» books everything and places the order (or lists what is missing), «Видалити чернетку» asks first.
 */

import { useToday } from "@/platform/businessDay";
import { useAuth } from "@/platform/auth/AuthContext";
import { useEffect, useRef, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "react-router-dom";
import { CheckCircle2, CloudOff, Loader2, Printer, Trash2 } from "lucide-react";
import { useConfirm } from "@/ui/ConfirmDialog";
import { useHideBottomNav } from "@/platform/shell/bottomNav";
import { Button } from "@/ui/Button";
import { cn } from "@/ui/utils";
import { Notice } from "@/ui/Notice";
import { useIsWide } from "@/ui/useMediaQuery";
import { errorCode, ordersApi } from "../api";
import { holdable, inShortForm, sums } from "../draft";
import { readShort, rememberShort } from "../formMode";
import { formatCurrency, uk } from "../i18n";
import { problemsOf } from "../problems";
import type { Catalog, Order, Problem } from "../types";
import { useOrderDraft } from "../useOrderDraft";
import { HoldBar } from "./HoldBar";
import { OrderFields } from "./OrderFields";
import { ProblemList } from "./ProblemList";
import { ProviderRow } from "./Provider";
import { ShortFields } from "./ShortFields";
import { STEP_COUNT, StepIndicator, stepsWithProblems } from "./OrderSteps";

const t = uk.orders;

/** The phone wizard step per draft, so coming back from the contract preview or reopening a draft keeps the page. */
const lastStep = new Map<number, number>();

export function DraftEditor({
  initial,
  catalog,
  onCreated,
  onPlaced,
}: {
  initial: Order | null;
  catalog: Catalog | undefined;
  onCreated: (o: Order) => void;
  onPlaced: (o: Order) => void;
}) {
  const navigate = useNavigate();
  const { session } = useAuth();
  const qc = useQueryClient();
  const stepRef = useRef(0);
  const ownerKey = `${session?.user_id ?? 0}:${session?.organisation?.id ?? 0}`;
  const d = useOrderDraft(
    initial,
    useToday(),
    (o) => {
      // The new draft opens at the page of its own id: keep the step the user is on.
      lastStep.set(o.id, stepRef.current);
      onCreated(o);
    },
    ownerKey,
    // The cached order follows every save, so a draft reopened offline starts from its last saved revision.
    (o) => qc.setQueryData(["orders", "order", o.id], o),
  );
  const { form, server } = d;
  const [holdBusy, setHoldBusy] = useState(false);
  const [holdError, setHoldError] = useState<string | null>(null);
  const [placing, setPlacing] = useState(false);
  const [refused, setRefused] = useState<Problem[] | null>(null);
  const confirm = useConfirm();
  // Phones: one of four steps at a time, with its own bottom bar instead of the app's navigation.
  const phone = !useIsWide();
  useHideBottomNav(phone);
  // The short form: one page with the date, the cemetery, the goods and the services.
  const [short, setShort] = useState(readShort);
  const chooseShort = (on: boolean) => {
    setShort(on);
    rememberShort(on);
    setRefused(null);
  };
  const steps = phone && !short;
  const [step, setStep] = useState(() => (initial ? (lastStep.get(initial.id) ?? 0) : 0));
  stepRef.current = step;
  const goStep = (i: number) => {
    const next = Math.max(0, Math.min(STEP_COUNT - 1, i));
    if (initial) lastStep.set(initial.id, next);
    setStep(next);
    window.scrollTo?.({ top: 0 });
  };
  const alertRef = useRef<HTMLDivElement>(null);

  const availability = useQuery({
    queryKey: ["orders", "availability", form.service_date, server?.id ?? 0],
    queryFn: () => ordersApi.availability(form.service_date, server?.id),
    enabled: Boolean(catalog?.bookings),
    refetchInterval: 30_000,
  });

  // Nothing is marked before the desk asks for something: an empty new form is not a list of mistakes.
  const problems = refused ?? [];
  const total = sums(form.lines);
  const flagged = stepsWithProblems(refused ?? []);
  useEffect(() => {
    if (refused && refused.length > 0) alertRef.current?.scrollIntoView?.({ block: "center" });
  }, [refused]);

  const keep = async (how: (id: number) => Promise<Order>, text?: string) => {
    setHoldError(null);
    setRefused(null);
    setHoldBusy(true);
    try {
      const saved = await d.flush();
      if (!saved) return;
      d.applyServer(await how(saved.id));
      if (text) d.setNotice({ text, kind: "ok" });
    } catch (err) {
      const ps = problemsOf(err, form.booking.same_car);
      if (ps.length > 0) setRefused(ps);
      setHoldError((err as Error).message);
    } finally {
      setHoldBusy(false);
      void availability.refetch();
    }
  };

  const hold = () => keep(ordersApi.hold, t.held);
  const reserve = () => keep(ordersApi.reserve);

  const release = async () => {
    if (!server) return;
    setHoldBusy(true);
    try {
      d.applyServer(await ordersApi.release(server.id));
      d.setNotice({ text: t.released, kind: "ok" });
    } catch (err) {
      setHoldError((err as Error).message);
    } finally {
      setHoldBusy(false);
      void availability.refetch();
    }
  };

  const done = async (partial: boolean) => {
    setRefused(null);
    setPlacing(true);
    try {
      const saved = await d.flush();
      if (!saved) return;
      if (!partial && saved.problems.length > 0) {
        setRefused(saved.problems);
        return;
      }
      const placed = await ordersApi.complete(saved.id, saved.revision, partial);
      d.stop();
      onPlaced(placed);
    } catch (err) {
      const ps = problemsOf(err, form.booking.same_car);
      if (ps.length > 0) setRefused(ps);
      else d.setNotice({ text: (err as Error).message, kind: "err" });
      if (errorCode(err).startsWith("busy")) void availability.refetch();
    } finally {
      setPlacing(false);
    }
  };

  const remove = () =>
    confirm.ask({
      title: t.deleteTitle,
      description: t.deleteText,
      actionLabel: t.deleteDraft,
      onConfirm: async () => {
        d.stop();
        try {
          if (server) await ordersApi.remove(server.id);
          navigate("/admin/orders?tab=orders", { replace: true, state: { notice: t.deleted } });
        } catch (err) {
          d.setNotice({ text: (err as Error).message, kind: "err" });
          d.resume();
        }
      },
    });

  const saveText =
    d.state === "saving" ? (
      <span className="inline-flex items-center gap-1.5">
        <Loader2 className="h-4 w-4 animate-spin" aria-hidden="true" />
        {t.saving}
      </span>
    ) : d.state === "error" || d.state === "refused" ? (
      <span className="inline-flex items-center gap-1.5 text-destructive">
        <CloudOff className="h-4 w-4" aria-hidden="true" />
        {d.state === "error" ? t.saveFailed : t.saveRefused}
      </span>
    ) : d.state === "pending" ? (
      t.unsaved
    ) : d.savedAt ? (
      <span className="inline-flex items-center gap-1.5">
        <CheckCircle2 className="h-4 w-4 text-primary" aria-hidden="true" />
        {t.saved(new Date(d.savedAt).toLocaleTimeString("uk-UA", { hour: "2-digit", minute: "2-digit" }))}
      </span>
    ) : null;

  const kept = server?.reserved
    ? { what: server.reservation ? `${server.reservation.start}–${server.reservation.end}, ${server.reservation.name}` : `${server.booking.ritual?.start ?? ""}, ${t.noHall.toLowerCase()}`, hall: server.reservation !== null }
    : null;
  const change: typeof d.update = (edit, mode) => {
    setRefused(null);
    setHoldError(null);
    d.update(edit, mode);
  };
  const holdBar = (
    <HoldBar
      holdUntil={server?.hold_until ?? null}
      holdable={holdable(form.booking)}
      busy={holdBusy}
      error={holdError}
      onHold={hold}
      onRelease={release}
      reserved={kept}
      onReserve={form.booking.ritual?.start ? reserve : undefined}
    />
  );
  // Everything that keeps the order from being placed can wait: offer to place it short.
  const canWait = !short && refused !== null && refused.length > 0 && refused.every((p) => p.later);
  const doneButton = (extra?: string) => (
    <Button type="button" size="lg" className={extra} onClick={() => void done(short)} isLoading={placing} title={short ? t.placeAnywayHint : t.doneHint}>
      {t.done}
    </Button>
  );

  return (
    <div className={cn("space-y-6", phone ? "pb-36" : "pb-28")}>
      <Notice message={d.notice} onDismiss={() => d.setNotice(null)} dismissLabel={uk.common.close} />
      <ProviderRow form={form} update={change} providers={catalog?.providers ?? []} tagOnly={steps && step > 0} />
      <div>
        <div role="group" aria-label={t.modeLabel} className="grid grid-cols-2 gap-1 rounded-control border border-border bg-surface p-1 sm:w-80">
          {[false, true].map((on) => (
            <button
              key={String(on)}
              type="button"
              aria-pressed={short === on}
              onClick={() => chooseShort(on)}
              className={cn(
                "min-h-touch rounded-control px-3 text-sm font-medium transition-colors focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-primary",
                short === on ? "bg-primary-soft text-primary" : "text-text-muted hover:text-text-main",
              )}
            >
              {on ? t.modeShort : t.modeFull}
            </button>
          ))}
        </div>
        {short && <p className="mt-2 text-sm text-text-muted">{t.modeShortHint}</p>}
      </div>
      {steps && <StepIndicator step={step} flagged={flagged} onGo={goStep} />}
      {short ? (
        <ShortFields form={form} update={change} catalog={catalog} availability={availability.data} problems={problems} holdSlot={holdBar} reserved={kept !== null} />
      ) : (
        <OrderFields step={steps ? step : undefined} form={form} update={change} catalog={catalog} availability={availability.data} problems={problems} holdSlot={holdBar} />
      )}

      <ProblemList
        ref={alertRef}
        problems={refused ?? []}
        title={t.problemsTitle}
        phone={steps}
        onStep={goStep}
        onOpen={(p) => {
          // The short form does not show this field.
          if (short && !inShortForm(p.field)) setShort(false);
        }}
      >
        {canWait && (
          <div className="mt-3 space-y-1 border-t border-destructive/20 pt-3">
            <Button type="button" variant="secondary" onClick={() => void done(true)} isLoading={placing}>
              {t.placeAnyway}
            </Button>
            <p className="text-text-muted">{t.placeAnywayHint}</p>
          </div>
        )}
      </ProblemList>

      {phone ? (
        <>
          {(!steps || step === STEP_COUNT - 1) && <div className="grid gap-2">
          <Button
            type="button"
            variant="outline"
            disabled={placing || !server}
            onClick={async () => {
              const saved = await d.flush();
              if (saved) navigate(`/print/order/${saved.id}`);
            }}
          >
            <Printer className="h-4 w-4" aria-hidden="true" />
            {t.printPreview}
          </Button>
          <Button type="button" variant="ghost" className="text-destructive hover:text-destructive" onClick={remove} disabled={placing}>
            <Trash2 className="h-4 w-4" aria-hidden="true" />
            {t.deleteDraft}
          </Button>
          </div>}
          <div className="fixed inset-x-0 bottom-0 z-40 border-t border-border bg-page px-4 pb-[max(0.5rem,env(safe-area-inset-bottom))] pt-2">
            <div className="flex items-baseline justify-between gap-3 text-sm">
              <p className="figure whitespace-nowrap font-semibold text-text-main">
                {t.total}: {formatCurrency(total.total)}
              </p>
              <p className="min-w-0 truncate text-xs text-text-muted" aria-live="polite">
                {saveText}
              </p>
            </div>
            <div className="mt-1 flex gap-2">
              {steps && step > 0 && (
                <Button type="button" variant="outline" size="lg" className="flex-1" onClick={() => goStep(step - 1)}>
                  {t.prev}
                </Button>
              )}
              {steps && step < STEP_COUNT - 1 ? (
                <Button type="button" size="lg" className="flex-2" onClick={() => goStep(step + 1)}>
                  {t.next}
                </Button>
              ) : (
                doneButton("flex-2")
              )}
            </div>
          </div>
        </>
      ) : (
        <div className="sticky bottom-0 z-10 -mx-4 border-t border-border bg-page/95 px-4 py-3 backdrop-blur sm:mx-0 sm:rounded-card sm:border">
          <div className="flex flex-wrap items-center gap-x-6 gap-y-2">
            <div className="min-w-0 flex-1 text-sm">
              <p className="figure text-text-main">
                {t.goodsSum}: {formatCurrency(total.goods)} · {t.servicesSum}: {formatCurrency(total.services)} ·{" "}
                <span className="font-semibold">
                  {t.total}: {formatCurrency(total.total)}
                </span>
              </p>
              <p className="text-text-muted" aria-live="polite">
                {saveText}
              </p>
            </div>
            <Button
              type="button"
              variant="ghost"
              disabled={placing || !server}
              onClick={async () => {
                const saved = await d.flush();
                if (saved) navigate(`/print/order/${saved.id}`);
              }}
            >
              <Printer className="h-4 w-4" aria-hidden="true" />
              {t.printPreview}
            </Button>
            <Button type="button" variant="ghost" className="text-destructive hover:text-destructive" onClick={remove} disabled={placing}>
              <Trash2 className="h-4 w-4" aria-hidden="true" />
              {t.deleteDraft}
            </Button>
            {doneButton()}
          </div>
        </div>
      )}
      {confirm.dialog}
    </div>
  );
}
