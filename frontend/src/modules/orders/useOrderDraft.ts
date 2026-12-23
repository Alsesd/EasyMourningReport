/**
 * Autosave of a draft order: text fields save after 600 ms of quiet, pickers and lines at once, and everything is
 * flushed when the tab is hidden or the page closes. One request at a time, leaving the page included: changes made
 * while a save is running go in the next one. The first change of a new order creates it, under a key chosen here,
 * so a retried create returns the same draft instead of a second one. A revision conflict loads the colleague's
 * version; a failed save of a draft keeps a copy on this device. A network failure, a busy or failing server is
 * retried by itself; a save the server refused (any other 4xx) waits for the next edit.
 *
 * The copy names the account, the division, the order and the revision it was based on. It is offered again only to
 * the same account and division, and only while the server still holds that revision; it then saves at that
 * revision, so a colleague's later save is never overwritten. A copy based on an older revision is dropped.
 */

import { useCallback, useEffect, useRef, useState } from "react";
import { errorCode, ordersApi } from "./api";
import { emptyDetails, emptyForm, formFromOrder, mergeSaved, toInput, type OrderForm } from "./draft";
import { uk } from "./i18n";
import type { Order } from "./types";

const t = uk.orders;
const RETRY_MS = 5000;

/** "error" is retried by itself; "refused" waits for the next edit. */
export type SaveState = "idle" | "pending" | "saving" | "saved" | "error" | "refused";

/** Whether the same request can succeed later: not when the server answered with a 4xx about the request itself. */
function worthRetrying(err: unknown): boolean {
  const status = (err as { status?: number } | null)?.status ?? 0;
  return status < 400 || status >= 500 || status === 408 || status === 429;
}

const localKey = (id: number | "new") => `orders.draft.${id}`;

/** A draft's unsaved form kept on this device: whose it is and the server revision it was edited from. */
interface LocalCopy {
  form: OrderForm;
  owner: string;
  order: number;
  base: number;
}

function readLocal(id: number): LocalCopy | null {
  try {
    const raw = localStorage.getItem(localKey(id));
    const copy = raw ? (JSON.parse(raw) as Partial<LocalCopy>) : null;
    if (!copy?.form || typeof copy.owner !== "string" || copy.order !== id || typeof copy.base !== "number") return null;
    // A copy written by an older build may lack fields added since.
    return { ...(copy as LocalCopy), form: { ...copy.form, details: { ...emptyDetails(), ...copy.form.details } } };
  } catch {
    return null;
  }
}

function writeLocal(copy: LocalCopy) {
  try {
    localStorage.setItem(localKey(copy.order), JSON.stringify(copy));
  } catch {
    // Storage full or blocked: the retry still runs.
  }
}

function clearLocal(id: number | "new") {
  try {
    localStorage.removeItem(localKey(id));
  } catch {
    // ignore
  }
}

/** A key naming a new draft on this device (crypto.randomUUID needs a secure context, so build it by hand). */
export function newClientKey(): string {
  const bytes = new Uint8Array(16);
  crypto.getRandomValues(bytes);
  return Array.from(bytes, (b) => b.toString(16).padStart(2, "0")).join("");
}

/**
 * owner names the signed-in account and its division ("user:organisation"); a local copy belongs to it.
 * onServer gets every version the server returns, also after the page was left.
 */
export function useOrderDraft(initial: Order | null, today: string, onCreated: (o: Order) => void, owner: string, onServer?: (o: Order) => void) {
  const restored = useRef(false);
  const staleCopy = useRef(false);
  const [form, setFormState] = useState<OrderForm>(() => {
    // Copies of new forms were never offered again (older builds wrote them): drop any that is left.
    clearLocal("new");
    if (!initial) return emptyForm(today);
    const local = readLocal(initial.id);
    if (!local || local.owner !== owner) return formFromOrder(initial);
    if (local.base !== initial.revision) {
      // A colleague saved after this copy was made: the server's version wins, the copy goes.
      clearLocal(initial.id);
      staleCopy.current = true;
      return formFromOrder(initial);
    }
    // A copy kept on this device after a failed save, of the revision the server still holds: continue from it.
    restored.current = true;
    return local.form;
  });
  const [server, setServer] = useState<Order | null>(initial);
  const [state, setState] = useState<SaveState>("idle");
  const [savedAt, setSavedAt] = useState<number | null>(null);
  const [notice, setNotice] = useState<{ text: string; kind: "warn" | "err" | "ok" } | null>(() =>
    staleCopy.current ? { text: t.localCopyStale, kind: "warn" } : null,
  );

  const formRef = useRef(form);
  const serverRef = useRef(server);
  const dirty = useRef(false);
  const inFlight = useRef<Promise<Order | null> | null>(null);
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const stopped = useRef(false);
  const unmounted = useRef(false);
  /** When the last failed save goes again: after RETRY_MS, at once (edited meanwhile), or only on the next edit. */
  const retryIn = useRef<number | null>(null);
  const clientKey = useRef(newClientKey());
  const onCreatedRef = useRef(onCreated);
  onCreatedRef.current = onCreated;
  const onServerRef = useRef(onServer);
  onServerRef.current = onServer;

  const setForm = (next: OrderForm) => {
    formRef.current = next;
    setFormState(next);
  };

  const applyServer = useCallback((o: Order) => {
    serverRef.current = o;
    setServer(o);
    onServerRef.current?.(o);
  }, []);

  const saveOnce = useCallback(async (): Promise<Order | null> => {
    dirty.current = false;
    const f = formRef.current;
    const keys = f.lines.map((l) => l.key);
    const srv = serverRef.current;
    setState("saving");
    try {
      const saved = srv
        ? await ordersApi.saveDraft(srv.id, toInput(f, srv.revision))
        : await ordersApi.createDraft({ ...toInput(f), client_key: clientKey.current });
      applyServer(saved);
      setForm(mergeSaved(formRef.current, keys, saved));
      if (srv) clearLocal(srv.id);
      // After the page was left, a new draft only saves: it must not take the user back to it.
      if (!srv && !unmounted.current) onCreatedRef.current(saved);
      if (saved.reserve_note) setNotice({ text: saved.reserve_note, kind: "warn" });
      if (saved.hold_dropped) setNotice({ text: t.holdDropped, kind: "warn" });
      setSavedAt(Date.now());
      setState(dirty.current ? "pending" : "saved");
      return saved;
    } catch (err) {
      let retry = worthRetrying(err);
      if (srv && errorCode(err) === "revision_conflict") {
        const fresh = await ordersApi.order(srv.id).catch((e: unknown) => {
          retry = worthRetrying(e);
          return null;
        });
        if (fresh) {
          applyServer(fresh);
          setForm(formFromOrder(fresh));
          dirty.current = false;
          setNotice({ text: `${(err as Error).message}`, kind: "warn" });
          setState("saved");
          // The caller has not reviewed this revision. Stop the pending hold or completion.
          return null;
        }
      }
      dirty.current = true;
      // A new form is retried from memory (its key makes the retry safe); a draft also keeps a copy on the device.
      if (srv) writeLocal({ form: formRef.current, owner, order: srv.id, base: srv.revision });
      // An edit made while the refused save was running is a new attempt of its own.
      retryIn.current = retry ? RETRY_MS : formRef.current !== f ? 0 : null;
      setState(retry ? "error" : "refused");
      if (!retry) setNotice({ text: (err as Error).message, kind: "err" });
      return null;
    }
  }, [applyServer, owner]);

  const flush = useCallback(async (): Promise<Order | null> => {
    clearTimeout(timer.current);
    while (inFlight.current) {
      if (!(await inFlight.current)) return null;
    }
    if (stopped.current || !dirty.current) return serverRef.current;
    const p = saveOnce();
    inFlight.current = p;
    try {
      const out = await p;
      if (!out && dirty.current && !stopped.current && !unmounted.current && retryIn.current !== null) {
        timer.current = setTimeout(() => void flush(), retryIn.current);
      }
      return out;
    } finally {
      inFlight.current = null;
    }
  }, [saveOnce]);

  const update = useCallback(
    (change: (f: OrderForm) => OrderForm, mode: "text" | "now" = "now") => {
      setForm(change(formRef.current));
      dirty.current = true;
      setState("pending");
      clearTimeout(timer.current);
      if (stopped.current) return; // kept for resume()
      timer.current = setTimeout(() => void flush(), mode === "text" ? 600 : 0);
    },
    [flush],
  );

  /** Stop saving (the draft is being deleted, or was placed). */
  const stop = useCallback(() => {
    stopped.current = true;
    clearTimeout(timer.current);
  }, []);

  /** Go on after stop() (the delete failed): a change not saved yet, made meanwhile included, is saved now. */
  const resume = useCallback(() => {
    stopped.current = false;
    if (dirty.current) void flush();
  }, [flush]);

  useEffect(() => {
    // Continue from a copy kept on this device: save it now.
    if (restored.current) {
      restored.current = false;
      dirty.current = true;
      void flush();
    }
  }, [flush]);

  useEffect(() => {
    const onHide = () => {
      if (document.visibilityState === "hidden") void flush();
    };
    const onPageHide = () => void flush();
    document.addEventListener("visibilitychange", onHide);
    window.addEventListener("pagehide", onPageHide);
    return () => {
      document.removeEventListener("visibilitychange", onHide);
      window.removeEventListener("pagehide", onPageHide);
    };
  }, [flush]);

  const flushRef = useRef(flush);
  flushRef.current = flush;
  useEffect(() => {
    unmounted.current = false;
    return () => {
      // Leaving the page: the last changes go through the same queue, after any save still running.
      unmounted.current = true;
      clearTimeout(timer.current);
      if (dirty.current && !stopped.current) void flushRef.current();
    };
  }, []);

  return { form, server, state, savedAt, notice, setNotice, update, flush, applyServer, stop, resume };
}
