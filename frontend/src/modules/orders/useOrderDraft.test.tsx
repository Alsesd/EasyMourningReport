import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, renderHook } from "@testing-library/react";
import { emptyDetails, formFromOrder } from "./draft";
import type { Order, OrderInput } from "./types";

const api = vi.hoisted(() => ({ createDraft: vi.fn(), saveDraft: vi.fn(), order: vi.fn() }));
vi.mock("./api", () => ({ ordersApi: api, errorCode: () => "" }));

import { useOrderDraft } from "./useOrderDraft";

function order(over: Partial<Order> = {}): Order {
  return {
    id: 5,
    status: "draft",
    organisation_id: 1,
    organisation_name: "Філія А",
    service_date: "2026-12-20",
    deceased: "",
    notes: "",
    military: false,
    booking: { ritual: null, delivery: null, carriers: null, same_car: false },
    details: emptyDetails(),
    items: [],
    goods_sum_cents: 0,
    services_sum_cents: 0,
    sum_cents: 0,
    goods_count: 0,
    prepared_count: 0,
    first_time: "",
    revision: 3,
    created_by: "Олена",
    updated_by: "Олена",
    updated_at: 1,
    placed_at: 0,
    hold_until: null,
    reserved: false,
    reservation: null,
    short: false,
    stale: false,
    problems: [],
    transport: null,
    history: [],
    mine: true,
    ...over,
  };
}

const OWNER = "3:1";
const copy = (base: number, owner = OWNER) =>
  localStorage.setItem("orders.draft.5", JSON.stringify({ form: { ...formFromOrder(order()), deceased: "З пристрою" }, owner, order: 5, base }));

/** A promise the test settles by hand. */
function deferred<T>() {
  let resolve!: (v: T) => void;
  let reject!: (e: unknown) => void;
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

beforeEach(() => {
  vi.useFakeTimers();
  api.createDraft.mockReset();
  api.saveDraft.mockReset();
  api.order.mockReset();
});

afterEach(() => {
  vi.useRealTimers();
  localStorage.clear();
});

describe("draft autosave", () => {
  it("retries a lost create with the same key and keeps no copy of a new form", async () => {
    api.createDraft.mockRejectedValueOnce(Object.assign(new Error("offline"), { status: 0 })).mockResolvedValueOnce(order({ id: 9, deceased: "Іваненко" }));
    const onCreated = vi.fn();
    const { result } = renderHook(() => useOrderDraft(null, "2026-12-20", onCreated, OWNER));
    act(() => result.current.update((f) => ({ ...f, deceased: "Іваненко" })));
    await act(() => vi.advanceTimersByTimeAsync(0));
    expect(result.current.state).toBe("error");
    expect(localStorage.getItem("orders.draft.new")).toBeNull();
    await act(() => vi.advanceTimersByTimeAsync(5000));
    expect(api.createDraft).toHaveBeenCalledTimes(2);
    const [first, second] = api.createDraft.mock.calls.map((c) => c[0] as OrderInput);
    expect(first.client_key).toMatch(/^[0-9a-f]{32}$/);
    expect(second.client_key).toBe(first.client_key);
    expect(onCreated).toHaveBeenCalledWith(expect.objectContaining({ id: 9 }));
  });

  it("continues from this device's copy only for the same account and the revision the server still holds", async () => {
    copy(3);
    api.saveDraft.mockResolvedValue(order({ revision: 4, deceased: "З пристрою" }));
    const { result } = renderHook(() => useOrderDraft(order(), "2026-12-20", vi.fn(), OWNER));
    expect(result.current.form.deceased).toBe("З пристрою");
    await act(() => vi.advanceTimersByTimeAsync(0));
    expect(api.saveDraft).toHaveBeenCalledWith(5, expect.objectContaining({ revision: 3, deceased: "З пристрою" }));
    expect(localStorage.getItem("orders.draft.5")).toBeNull();
  });

  it("ignores another account's copy and drops a copy a colleague's save made stale", async () => {
    copy(3, "7:1");
    const other = renderHook(() => useOrderDraft(order(), "2026-12-20", vi.fn(), OWNER));
    expect(other.result.current.form.deceased).toBe("");
    expect(localStorage.getItem("orders.draft.5")).not.toBeNull();
    other.unmount();

    copy(2);
    const { result } = renderHook(() => useOrderDraft(order({ revision: 3, deceased: "Колега" }), "2026-12-20", vi.fn(), OWNER));
    expect(result.current.form.deceased).toBe("Колега");
    expect(result.current.notice?.kind).toBe("warn");
    expect(localStorage.getItem("orders.draft.5")).toBeNull();
    await act(() => vi.advanceTimersByTimeAsync(0));
    expect(api.saveDraft).not.toHaveBeenCalled();
  });

  it("keeps a copy with its base revision when a save fails", async () => {
    api.saveDraft.mockRejectedValue(Object.assign(new Error("offline"), { status: 0 }));
    const { result, unmount } = renderHook(() => useOrderDraft(order(), "2026-12-20", vi.fn(), OWNER));
    act(() => result.current.update((f) => ({ ...f, deceased: "Нове" })));
    await act(() => vi.advanceTimersByTimeAsync(0));
    const kept = JSON.parse(localStorage.getItem("orders.draft.5")!);
    expect(kept).toMatchObject({ owner: OWNER, order: 5, base: 3, form: { deceased: "Нове" } });
    unmount();
  });

  it.each([400, 403, 404, 409, 422])("a save refused with %i waits for the next edit and keeps the device copy", async (status) => {
    api.saveDraft.mockRejectedValue(Object.assign(new Error("Не можна"), { status }));
    const { result, unmount } = renderHook(() => useOrderDraft(order(), "2026-12-20", vi.fn(), OWNER));
    act(() => result.current.update((f) => ({ ...f, deceased: "Нове" })));
    await act(() => vi.advanceTimersByTimeAsync(30_000));
    expect(api.saveDraft).toHaveBeenCalledTimes(1);
    expect(result.current.state).toBe("refused");
    expect(result.current.notice).toEqual({ text: "Не можна", kind: "err" });
    expect(JSON.parse(localStorage.getItem("orders.draft.5")!)).toMatchObject({ base: 3, form: { deceased: "Нове" } });

    api.saveDraft.mockResolvedValue(order({ revision: 4, deceased: "Виправлено" }));
    act(() => result.current.update((f) => ({ ...f, deceased: "Виправлено" })));
    await act(() => vi.advanceTimersByTimeAsync(0));
    expect(api.saveDraft).toHaveBeenCalledTimes(2);
    expect(result.current.state).toBe("saved");
    expect(localStorage.getItem("orders.draft.5")).toBeNull();
    unmount();
  });

  it.each([0, 408, 429, 500, 503])("a save that failed with %i goes again by itself", async (status) => {
    api.saveDraft.mockRejectedValueOnce(Object.assign(new Error("збій"), { status })).mockResolvedValueOnce(order({ revision: 4 }));
    const { result } = renderHook(() => useOrderDraft(order(), "2026-12-20", vi.fn(), OWNER));
    act(() => result.current.update((f) => ({ ...f, deceased: "Нове" })));
    await act(() => vi.advanceTimersByTimeAsync(0));
    expect(result.current.state).toBe("error");
    await act(() => vi.advanceTimersByTimeAsync(5000));
    expect(api.saveDraft).toHaveBeenCalledTimes(2);
    expect(result.current.state).toBe("saved");
  });

  it("saves an edit made while a refused save was still running", async () => {
    const running = deferred<Order>();
    api.saveDraft.mockReturnValueOnce(running.promise).mockResolvedValueOnce(order({ revision: 4, deceased: "Друге" }));
    const { result } = renderHook(() => useOrderDraft(order(), "2026-12-20", vi.fn(), OWNER));
    act(() => result.current.update((f) => ({ ...f, deceased: "Перше" })));
    await act(() => vi.advanceTimersByTimeAsync(0));
    act(() => result.current.update((f) => ({ ...f, deceased: "Друге" })));
    await act(() => vi.advanceTimersByTimeAsync(0));
    await act(async () => running.reject(Object.assign(new Error("Не можна"), { status: 422 })));
    await act(() => vi.advanceTimersByTimeAsync(0));
    expect(api.saveDraft).toHaveBeenCalledTimes(2);
    expect(api.saveDraft.mock.calls[1][1]).toMatchObject({ deceased: "Друге" });
  });

  it("saves nothing while stopped and everything after resume()", async () => {
    api.saveDraft.mockResolvedValue(order({ revision: 4, deceased: "Нове" }));
    const { result } = renderHook(() => useOrderDraft(order(), "2026-12-20", vi.fn(), OWNER));
    act(() => result.current.stop());
    act(() => result.current.update((f) => ({ ...f, deceased: "Нове" })));
    await act(() => vi.advanceTimersByTimeAsync(10_000));
    expect(api.saveDraft).not.toHaveBeenCalled();
    act(() => result.current.resume());
    await act(() => vi.advanceTimersByTimeAsync(0));
    expect(api.saveDraft).toHaveBeenCalledWith(5, expect.objectContaining({ deceased: "Нове" }));
  });

  it("leaving the page while a save runs queues the last change after it, once", async () => {
    const running = deferred<Order>();
    api.saveDraft.mockReturnValueOnce(running.promise).mockResolvedValueOnce(order({ revision: 5 }));
    const { result, unmount } = renderHook(() => useOrderDraft(order(), "2026-12-20", vi.fn(), OWNER));
    act(() => result.current.update((f) => ({ ...f, deceased: "Перше" })));
    await act(() => vi.advanceTimersByTimeAsync(0));
    expect(api.saveDraft).toHaveBeenCalledTimes(1);
    act(() => result.current.update((f) => ({ ...f, deceased: "Друге" }), "text"));
    unmount();
    expect(api.saveDraft).toHaveBeenCalledTimes(1);
    await act(async () => running.resolve(order({ revision: 4, deceased: "Перше" })));
    await act(() => vi.advanceTimersByTimeAsync(0));
    expect(api.saveDraft).toHaveBeenCalledTimes(2);
    expect(api.saveDraft.mock.calls[1]).toEqual([5, expect.objectContaining({ revision: 4, deceased: "Друге" })]);
    await act(() => vi.advanceTimersByTimeAsync(10_000));
    expect(api.saveDraft).toHaveBeenCalledTimes(2);
  });

  it("does not take the user back to a new draft whose create finishes after they left", async () => {
    const running = deferred<Order>();
    api.createDraft.mockReturnValueOnce(running.promise);
    const onCreated = vi.fn();
    const { result, unmount } = renderHook(() => useOrderDraft(null, "2026-12-20", onCreated, OWNER));
    act(() => result.current.update((f) => ({ ...f, deceased: "Іваненко" })));
    await act(() => vi.advanceTimersByTimeAsync(0));
    unmount();
    await act(async () => running.resolve(order({ id: 9 })));
    await act(() => vi.advanceTimersByTimeAsync(0));
    expect(api.createDraft).toHaveBeenCalledTimes(1);
    expect(onCreated).not.toHaveBeenCalled();
  });
});
