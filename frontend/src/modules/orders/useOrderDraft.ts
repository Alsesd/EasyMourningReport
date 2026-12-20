/**
 * Autosave of a draft order: text fields save after 600 ms of quiet, pickers and lines at once, and everything is
 * flushed when the tab is hidden or the page closes. One request at a time; changes made while a save is running
 * go in the next one. The first change of a new order creates it. A revision conflict loads the colleague's version;
 * a failed save keeps the form on this device and retries.
 */

import { useCallback, useEffect, useRef, useState } from "react";
import { errorCode, ordersApi } from "./api";
import { emptyForm, formFromOrder, mergeSaved, toInput, type OrderForm } from "./draft";
import { uk } from "./i18n";
import type { Order } from "./types";

const t = uk.orders;
const RETRY_MS = 5000;

export type SaveState = "idle" | "pending" | "saving" | "saved" | "error";

const localKey = (id: number | "new") => `orders.draft.${id}`;

function readLocal(id: number): { form: OrderForm; at: number } | null {
  try {
    const raw = localStorage.getItem(localKey(id));
    return raw ? (JSON.parse(raw) as { form: OrderForm; at: number }) : null;
  } catch {
    return null;
  }
}

function writeLocal(id: number | "new", form: OrderForm) {
  try {
    localStorage.setItem(localKey(id), JSON.stringify({ form, at: Date.now() }));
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

export function useOrderDraft(initial: Order | null, today: string, onCreated: (o: Order) => void) {
  const restored = useRef(false);
  const [form, setFormState] = useState<OrderForm>(() => {
    if (!initial) return emptyForm(today);
    const local = readLocal(initial.id);
    restored.current = Boolean(local && local.at > initial.updated_at * 1000);
    // A copy kept on this device after a failed save, newer than the server's: continue from it (it saves again).
    return local && local.at > initial.updated_at * 1000 ? local.form : formFromOrder(initial);
  });
  const [server, setServer] = useState<Order | null>(initial);
  const [state, setState] = useState<SaveState>("idle");
  const [savedAt, setSavedAt] = useState<number | null>(null);
  const [notice, setNotice] = useState<{ text: string; kind: "warn" | "err" | "ok" } | null>(null);

  const formRef = useRef(form);
  const serverRef = useRef(server);
  const dirty = useRef(false);
  const inFlight = useRef<Promise<Order | null> | null>(null);
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const stopped = useRef(false);
  const onCreatedRef = useRef(onCreated);
  onCreatedRef.current = onCreated;

  const setForm = (next: OrderForm) => {
    formRef.current = next;
    setFormState(next);
  };

  const applyServer = useCallback((o: Order) => {
    serverRef.current = o;
    setServer(o);
  }, []);

  const saveOnce = useCallback(async (): Promise<Order | null> => {
    dirty.current = false;
    const f = formRef.current;
    const keys = f.lines.map((l) => l.key);
    const srv = serverRef.current;
    setState("saving");
    try {
      const saved = srv ? await ordersApi.saveDraft(srv.id, toInput(f, srv.revision)) : await ordersApi.createDraft(toInput(f));
      applyServer(saved);
      setForm(mergeSaved(formRef.current, keys, saved));
      clearLocal(srv ? srv.id : "new");
      if (!srv) onCreatedRef.current(saved);
      if (saved.hold_dropped) setNotice({ text: t.holdDropped, kind: "warn" });
      setSavedAt(Date.now());
      setState(dirty.current ? "pending" : "saved");
      return saved;
    } catch (err) {
      if (srv && errorCode(err) === "revision_conflict") {
        const fresh = await ordersApi.order(srv.id).catch(() => null);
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
      writeLocal(srv ? srv.id : "new", formRef.current);
      setState("error");
      if ((err as { status?: number }).status === 422 || (err as { status?: number }).status === 400) {
        setNotice({ text: (err as Error).message, kind: "err" });
      }
      return null;
    }
  }, [applyServer]);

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
      if (!out && dirty.current && !stopped.current) timer.current = setTimeout(() => void flush(), RETRY_MS);
      return out;
    } finally {
      inFlight.current = null;
    }
  }, [saveOnce]);

  const update = useCallback(
    (change: (f: OrderForm) => OrderForm, mode: "text" | "now" = "now") => {
      if (stopped.current) return;
      setForm(change(formRef.current));
      dirty.current = true;
      setState("pending");
      clearTimeout(timer.current);
      timer.current = setTimeout(() => void flush(), mode === "text" ? 600 : 0);
    },
    [flush],
  );

  /** Stop saving (the draft was deleted or placed). */
  const stop = useCallback(() => {
    stopped.current = true;
    dirty.current = false;
    clearTimeout(timer.current);
  }, []);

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
      clearTimeout(timer.current);
      if (dirty.current && !stopped.current) void saveOnce();
    };
  }, [flush, saveOnce]);

  return { form, server, state, savedAt, notice, setNotice, update, flush, applyServer, stop };
}
