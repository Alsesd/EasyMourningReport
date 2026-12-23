/**
 * Whether taking the person away from what is on the screen would interrupt them: an open dialog or menu, a field
 * being typed in, a form with something entered, or a page that guards its unsaved changes (`beforeunload`).
 */

import { useEffect, useState } from "react";

const edited = new Set<Element>();
if (typeof document !== "undefined") {
  const note = (e: Event) => {
    if (e.target instanceof Element && e.target.closest("form, [role='dialog']")) edited.add(e.target);
  };
  document.addEventListener("input", note, true);
  document.addEventListener("change", note, true);
}

function typing(): boolean {
  const el = document.activeElement;
  if (el instanceof HTMLInputElement) return !["button", "submit", "reset", "checkbox", "radio", "file", "range"].includes(el.type);
  return el instanceof HTMLTextAreaElement || el instanceof HTMLSelectElement || (el instanceof HTMLElement && el.isContentEditable);
}

function formInProgress(): boolean {
  for (const el of edited) if (!el.isConnected) edited.delete(el);
  return edited.size > 0;
}

/** Asks the pages' own guards the question the browser asks when a tab is being closed. */
function guarded(): boolean {
  return !window.dispatchEvent(new Event("beforeunload", { cancelable: true }));
}

export function personIsBusy(): boolean {
  return document.querySelector("[role='dialog'], [role='alertdialog'], [role='menu']") !== null || typing() || formInProgress() || guarded();
}

const RECHECK_MS = 2000;

/**
 * For a dialog nobody asked for: true from the first moment the person is not busy and no form is on the page, and
 * then until `wanted` ends (the dialog itself must not count as an interruption).
 */
export function useQuietMoment(wanted: boolean): boolean {
  const [quiet, setQuiet] = useState(false);
  useEffect(() => {
    if (!wanted) {
      setQuiet(false);
      return;
    }
    const check = () => {
      if (personIsBusy() || document.querySelector("main form")) return;
      setQuiet(true);
      window.clearInterval(timer);
    };
    const timer = window.setInterval(check, RECHECK_MS);
    check();
    return () => window.clearInterval(timer);
  }, [wanted]);
  return wanted && quiet;
}
