import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { QueryClient, QueryClientProvider, onlineManager } from "@tanstack/react-query";
import { AuthProvider } from "@/platform/auth/AuthContext";
import { SESSION_KEY } from "@/platform/auth/queryClient";
import type { SessionDTO } from "@/platform/api/types";
import { mockFetch, type Call } from "@/test/fetchMock";
import OrderPage from "./OrderPage";
import OrdersPage from "./OrdersPage";
import { todayIso } from "../i18n";
import type { Catalog, Order, Ritual } from "../types";
import { emptyDetails } from "../draft";
import PrintPage from "./PrintPage";

const session: SessionDTO = {
  user_id: 3,
  login: "desk",
  full_name: "Олена",
  organisation: { id: 1, name: "Філія А" },
  roles: ["Стіл"],
  permissions: ["orders.create", "orders.view", "orders.prepare"],
  modules: ["orders"],
  period: "2026-12",
} as unknown as SessionDTO;

const catalog: Catalog = {
  goods: ["Вінок малий", "Вінок великий", "Вінок сосновий", "Вінок живий", "Свічка"].map((name, i) => ({ id: i + 1, name, price_cents: 10000 * (i + 1) })),
  services: [{ id: 20, name: "Оформлення залу", price_cents: 150000 }],
  bookings: true,
  providers: [{ id: 3, name: "Служба «Спокій»", archived: false }],
  next_number: "А-118",
};

const availability = {
  date: todayIso(),
  step_minutes: 30,
  ritual_minutes: 120,
  trip_minutes: 60,
  places: [{ id: 4, kind: "mourning_house", name: "Зал «Світлиця»", busy: [], free_starts: ["09:00", "09:30"] }],
  cars: [{ id: 1, plate: "АА 1111 АА", label: "Катафалк", busy: [] }],
};

function order(over: Partial<Order> = {}): Order {
  return {
    id: 5,
    status: "draft",
    organisation_id: 1,
    organisation_name: "Філія А",
    service_date: todayIso(),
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
    revision: 1,
    created_by: "Олена",
    updated_by: "Олена",
    updated_at: Math.floor(Date.now() / 1000),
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

/** A 422 of «Готово» on one field. */
const refusal = (loc: string[], msg: string) => [422, { detail: "Некоректні дані запиту.", errors: [{ loc: ["body", ...loc], msg }] }];

function renderAt(path: string, routes: Record<string, unknown>, visited: Order[] = []): Call[] {
  const calls = mockFetch({ "GET /api/v1/session": session, "GET /api/v1/orders/catalog": catalog, "GET /api/v1/orders/availability": availability, ...routes });
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  // Orders seen earlier in this visit: they and the session are in the cache already.
  if (visited.length > 0) client.setQueryData(SESSION_KEY, session);
  for (const o of visited) client.setQueryData(["orders", "order", o.id], o);
  render(
    <QueryClientProvider client={client}>
      <AuthProvider>
        <MemoryRouter initialEntries={[path]}>
          <Routes>
            <Route path="/admin/orders" element={<OrdersPage />} />
            <Route path="/admin/orders/:id" element={<OrderPage />} />
            <Route path="/print/order/:id" element={<PrintPage />} />
          </Routes>
        </MemoryRouter>
      </AuthProvider>
    </QueryClientProvider>,
  );
  return calls;
}

afterEach(() => {
  vi.unstubAllGlobals();
  localStorage.clear();
});

describe("order desk", () => {
  // Desktop by default (the test setup reports no media match, i.e. a phone); the phone flow stubs its own.
  beforeEach(() => {
    vi.stubGlobal("matchMedia", (query: string) => ({ matches: true, media: query, addEventListener: () => undefined, removeEventListener: () => undefined }));
  });

  it("creates the draft on the first change (autosave) and finds goods with 3 suggestions", async () => {
    const calls = renderAt("/admin/orders/new", { "POST /api/v1/orders/drafts": [201, order({ deceased: "Іваненко" })] });
    const name = await screen.findByRole("textbox", { name: /ПІБ померлого/ });
    fireEvent.change(name, { target: { value: "Іваненко" } });
    await waitFor(() => expect(calls.some((c) => c.method === "POST" && c.url.endsWith("/orders/drafts"))).toBe(true));
    const post = calls.find((c) => c.method === "POST")!;
    expect((post.body as { deceased: string }).deceased).toBe("Іваненко");

    const search = screen.getByRole("combobox", { name: "Знайти товар" });
    fireEvent.focus(search);
    fireEvent.change(search, { target: { value: "Вінок" } });
    const list = await screen.findByRole("listbox");
    expect(within(list).getAllByRole("option")).toHaveLength(3);
  });

  it("stops completion when saving the last edit discovers a colleague's revision", async () => {
    const calls = renderAt("/admin/orders/5", {
      "GET /api/v1/orders/5": order({ deceased: "Іваненко", revision: 2 }),
      "PUT /api/v1/orders/5/draft": [409, { code: "revision_conflict", detail: "Показано іншу версію." }],
    });
    const field = await screen.findByRole("textbox", { name: /ПІБ померлого/ });
    fireEvent.change(field, { target: { value: "Інше ім’я" } });
    fireEvent.click(screen.getByRole("button", { name: "Готово" }));
    await waitFor(() => expect((field as HTMLInputElement).value).toBe("Іваненко"));
    expect(calls.some((c) => c.url.endsWith("/complete"))).toBe(false);
    expect(await screen.findByText("Показано іншу версію.")).toBeDefined();
    fireEvent.click(screen.getByRole("button", { name: "Готово" }));
    await waitFor(() => expect(calls.some((c) => c.url.endsWith("/complete"))).toBe(true));
  });

  it("opens a draft visited before from the server's version, not the cached one", async () => {
    const calls = renderAt(
      "/admin/orders/5",
      { "GET /api/v1/orders/5": order({ deceased: "Нове ім’я", revision: 2 }), "PUT /api/v1/orders/5/draft": order({ deceased: "Ще новіше", revision: 3 }) },
      [order({ deceased: "Старе ім’я", revision: 1 })],
    );
    const field = (await screen.findByRole("textbox", { name: /ПІБ померлого/ })) as HTMLInputElement;
    expect(field.value).toBe("Нове ім’я");
    fireEvent.change(field, { target: { value: "Ще новіше" } });
    await waitFor(() => expect(calls.find((c) => c.method === "PUT")?.body).toMatchObject({ revision: 2, deceased: "Ще новіше" }));
  });

  it("offline, opens the cached draft and keeps the editor when the connection returns", async () => {
    onlineManager.setOnline(false);
    try {
      renderAt("/admin/orders/5", { "GET /api/v1/orders/5": order({ deceased: "З сервера", revision: 2 }) }, [order({ deceased: "З кешу" })]);
      const field = (await screen.findByRole("textbox", { name: /ПІБ померлого/ })) as HTMLInputElement;
      expect(field.value).toBe("З кешу");
      act(() => onlineManager.setOnline(true));
      await screen.findByRole("heading", { name: "З сервера" });
      expect(field.isConnected).toBe(true);
    } finally {
      onlineManager.setOnline(true);
    }
  });

  it("goes on saving after the delete failed", async () => {
    const calls = renderAt("/admin/orders/5", {
      "GET /api/v1/orders/5": order({ deceased: "Іваненко" }),
      "DELETE /api/v1/orders/5": [500, { detail: "Сервер зайнятий." }],
      "PUT /api/v1/orders/5/draft": order({ deceased: "Петренко", revision: 2 }),
    });
    fireEvent.click(await screen.findByRole("button", { name: "Видалити чернетку" }));
    fireEvent.click(within(await screen.findByRole("dialog")).getByRole("button", { name: "Видалити чернетку" }));
    expect(await screen.findByText("Сервер зайнятий.")).toBeDefined();
    const field = screen.getByRole("textbox", { name: /ПІБ померлого/ });
    fireEvent.change(field, { target: { value: "Петренко" } });
    await waitFor(() => expect(calls.some((c) => c.method === "PUT" && (c.body as { deceased: string }).deceased === "Петренко")).toBe(true));
    expect((field as HTMLInputElement).value).toBe("Петренко");
  });

  it("lists what is missing instead of placing an incomplete draft", async () => {
    renderAt("/admin/orders/5", {
      "GET /api/v1/orders/5": order({ problems: [{ field: "deceased", message: "Вкажіть ПІБ померлого" }] }),
      "POST /api/v1/orders/5/complete": refusal(["deceased"], "Вкажіть ПІБ померлого"),
    });
    expect(await screen.findByText("Для підпису ще: 1")).toBeDefined();
    fireEvent.click(await screen.findByRole("button", { name: "Готово" }));
    const alert = await screen.findByRole("alert");
    expect(alert.textContent).toContain("Вкажіть ПІБ померлого");
  });

  describe("on a phone", () => {
    const phone = () => {
      vi.stubGlobal("matchMedia", (query: string) => ({ matches: false, media: query, addEventListener: () => undefined, removeEventListener: () => undefined }));
      window.scrollTo = vi.fn();
    };

    it("walks the four steps with Назад / Далі and names the step of a problem at «Готово»", async () => {
      phone();
      renderAt("/admin/orders/5", {
        "GET /api/v1/orders/5": order({ problems: [{ field: "details.cemetery_id", message: "Оберіть кладовище" }] }),
        "POST /api/v1/orders/5/complete": refusal(["details", "cemetery_id"], "Оберіть кладовище"),
      });
      expect(await screen.findByText("Крок 1 з 4 · Хто")).toBeTruthy();
      expect(screen.queryByRole("button", { name: "Готово" })).toBeNull();
      expect(screen.queryByRole("button", { name: "Назад" })).toBeNull();
      fireEvent.click(screen.getByRole("button", { name: "Далі" }));
      expect(screen.getByText("Крок 2 з 4 · Дата й винос")).toBeTruthy();
      fireEvent.click(screen.getByRole("button", { name: "Крок 3: Послуги й товари" }));
      expect(screen.getByText("Крок 3 з 4 · Послуги й товари")).toBeTruthy();
      fireEvent.click(screen.getByRole("button", { name: "Далі" }));
      fireEvent.click(screen.getByRole("button", { name: "Готово" }));
      const jump = await screen.findByRole("button", { name: /Дата й винос: Оберіть кладовище/ });
      fireEvent.click(jump);
      expect(screen.getByText("Крок 2 з 4 · Дата й винос")).toBeTruthy();
    });

    it("offers «Готово» on any step once the contract can be signed", async () => {
      phone();
      const calls = renderAt("/admin/orders/5", { "GET /api/v1/orders/5": order({ problems: [] }), "POST /api/v1/orders/5/complete": order({ status: "placed" }) });
      expect(await screen.findByText("Досить для підпису")).toBeTruthy();
      expect(screen.getByRole("button", { name: "Далі" })).toBeTruthy();
      fireEvent.click(screen.getByRole("button", { name: "Готово" }));
      await waitFor(() => expect(calls.find((c) => c.url.endsWith("/complete"))?.body).toEqual({ revision: 1 }));
    });
  });

  it("deletes a draft only after confirmation", async () => {
    const calls = renderAt("/admin/orders/5", { "GET /api/v1/orders/5": order({ deceased: "Іваненко" }), "DELETE /api/v1/orders/5": { message: "ok" }, "GET /api/v1/orders/drafts": { items: [] }, "GET /api/v1/orders": { from: "", to: "", items: [] } });
    fireEvent.click(await screen.findByRole("button", { name: "Видалити чернетку" }));
    const dialog = await screen.findByRole("dialog");
    expect(dialog.textContent).toContain("Це не можна скасувати");
    expect(calls.some((c) => c.method === "DELETE")).toBe(false);
    fireEvent.click(within(dialog).getByRole("button", { name: "Видалити чернетку" }));
    await waitFor(() => expect(calls.some((c) => c.method === "DELETE" && c.url.endsWith("/orders/5"))).toBe(true));
  });

  it("holds the chosen hall after saving the choice", async () => {
    const withRitual = order({ deceased: "Іваненко", booking: { ritual: { place_id: 4, start: "09:00" }, delivery: null, carriers: null, same_car: false } });
    const calls = renderAt("/admin/orders/5", {
      "GET /api/v1/orders/5": withRitual,
      "POST /api/v1/orders/5/hold": { ...withRitual, hold_until: Math.floor(Date.now() / 1000) + 1200 },
    });
    fireEvent.click(await screen.findByRole("button", { name: "Забронювати на 20 хв" }));
    expect(await screen.findByText(/Заброньовано до/)).toBeDefined();
    expect(screen.getByRole("button", { name: "Продовжити ще на 20 хв" })).toBeDefined();
    expect(calls.some((c) => c.method === "POST" && c.url.endsWith("/hold"))).toBe(true);
  });

  it("corrects a placed order in one step with a reason", async () => {
    const placed = order({
      status: "placed",
      deceased: "Іваненко",
      revision: 4,
      placed_at: 1,
      items: [
        { id: 11, kind: "goods", product_id: 1, name: "Вінок малий", unit_price_cents: 10000, quantity: 1, ready_by: "", prepared_at: 0, prepared_by: "", sum_cents: 10000, catalog_price_cents: 10000, due: "09:00", overdue: false },
      ],
      goods_count: 1,
      history: [{ at: 1, user_name: "Олена", kind: "placed", note: "100,00 ₴", lines: [] }],
    });
    const calls = renderAt("/admin/orders/5", { "GET /api/v1/orders/5": placed, "POST /api/v1/orders/5/correction": { ...placed, revision: 5 } });
    fireEvent.click(await screen.findByRole("button", { name: "Коригування" }));
    const dialog = await screen.findByRole("dialog");
    fireEvent.click(within(dialog).getByRole("button", { name: "Почати коригування" }));
    expect(await within(dialog).findByText("Причина — щонайменше 3 символи.")).toBeDefined();
    fireEvent.change(within(dialog).getByRole("textbox"), { target: { value: "Родина додала вінок" } });
    fireEvent.click(within(dialog).getByRole("button", { name: "Почати коригування" }));
    expect(await screen.findByText("Коригування · причина: Родина додала вінок")).toBeDefined();
    fireEvent.click(screen.getByRole("button", { name: "Зберегти коригування" }));
    await waitFor(() => expect(calls.some((c) => c.url.endsWith("/correction"))).toBe(true));
    const body = calls.find((c) => c.url.endsWith("/correction"))!.body as { reason: string; revision: number };
    expect(body).toMatchObject({ reason: "Родина додала вінок", revision: 4 });
  });

  it("does not mark an unfinished form as wrong before «Готово»", async () => {
    renderAt("/admin/orders/5", { "GET /api/v1/orders/5": order({ problems: [{ field: "deceased", message: "Вкажіть ПІБ померлого" }] }) });
    await screen.findByRole("button", { name: "Готово" });
    expect(screen.queryByText("Вкажіть ПІБ померлого")).toBeNull();
  });

  it("offers what is free when someone else took the car, and marks the car field", async () => {
    const booking = { ritual: null, delivery: { car_id: 1, time: "10:00", departure: "Морг", destination: "Дім" }, carriers: null, same_car: false } as unknown as Order["booking"];
    const taken = { ...availability, cars: [{ id: 1, plate: "АА 1111 АА", label: "Катафалк", busy: [{ start: "09:00", end: "12:00" }] }, { id: 2, plate: "АА 2222 АА", label: "Бус", busy: [] }] };
    const draft = order({ deceased: "Іваненко", booking });
    const calls = renderAt("/admin/orders/5", {
      "GET /api/v1/orders/5": draft,
      "GET /api/v1/orders/availability": taken,
      "PUT /api/v1/orders/5/draft": { ...draft, revision: 2 },
      "POST /api/v1/orders/5/hold": [409, { detail: "Авто вже зайняте", code: "busy_delivery" }],
    });
    fireEvent.click(await screen.findByRole("button", { name: "Забронювати на 20 хв" }));
    expect(await screen.findByRole("button", { name: "Авто вже зайняте" })).toBeDefined();
    fireEvent.click(await screen.findByRole("button", { name: "АА 2222 АА" }));
    await waitFor(() => expect(calls.some((c) => c.method === "PUT" && (c.body as Order).booking.delivery?.car_id === 2)).toBe(true));
    expect(screen.queryByRole("button", { name: "Авто вже зайняте" })).toBeNull();
  });

  const refusedTransport: Order["transport"] = { status: "rejected", status_label: "Відхилено", ritual: null, delivery: null, carriers: null, changes: [], needs_action: true, note: "Немає водія" };

  it("says why the transport was refused and books it again in one step", async () => {
    const placed = order({ status: "placed", deceased: "Іваненко", revision: 4, placed_at: 1, transport: refusedTransport });
    const calls = renderAt("/admin/orders/5", { "GET /api/v1/orders/5": placed, "POST /api/v1/orders/5/correction": { ...placed, revision: 5 } });
    const alert = await screen.findByRole("alert");
    expect(alert.textContent).toContain("Диспетчер відхилив транспорт");
    expect(alert.textContent).toContain("Немає водія");
    fireEvent.click(within(alert).getByRole("button", { name: "Забронювати знову" }));
    fireEvent.click(await screen.findByRole("button", { name: "Зберегти коригування" }));
    await waitFor(() => expect(calls.some((c) => c.url.endsWith("/correction"))).toBe(true));
    expect(calls.find((c) => c.url.endsWith("/correction"))!.body).toMatchObject({ rebook: true, revision: 4 });
  });

  it("puts orders that lost their transport first, whatever week is shown, and finds an order by name", async () => {
    const lost = order({ id: 8, status: "placed", deceased: "Втрачений", transport: refusedTransport });
    const rows = [order({ id: 6, status: "placed", deceased: "Петренко" }), order({ id: 7, status: "placed", deceased: "Коваль" })];
    renderAt("/admin/orders?tab=orders", {
      "GET /api/v1/orders/drafts": { items: [order({ id: 9, deceased: "Забутий", stale: true })] },
      "GET /api/v1/orders": (c: Call) => ({ from: "", to: "", items: c.url.includes("status=action") ? [lost] : rows }),
    });
    const action = await screen.findByRole("region", { name: "Потрібна дія" });
    expect(within(action).getByText("Втрачений")).toBeDefined();
    const placed = screen.getByRole("region", { name: "Оформлені" });
    expect(await within(placed).findByText("Коваль")).toBeDefined();
    fireEvent.change(within(placed).getByRole("searchbox"), { target: { value: "петр" } });
    expect(within(placed).queryByText("Коваль")).toBeNull();
    expect(within(placed).getByText("Петренко")).toBeDefined();
    expect(screen.getAllByRole("region").at(-1)?.textContent).toContain("Забутий");
  });

  it("ticks a goods line as prepared on the order card", async () => {
    const placed = order({
      status: "placed",
      deceased: "Іваненко",
      items: [
        { id: 11, kind: "goods", product_id: 1, name: "Вінок малий", unit_price_cents: 10000, quantity: 2, ready_by: "", prepared_at: 0, prepared_by: "", sum_cents: 20000, catalog_price_cents: 10000, due: "09:00", overdue: true },
      ],
      goods_count: 1,
    });
    const calls = renderAt("/admin/orders/5", { "GET /api/v1/orders/5": placed, "PUT /api/v1/orders/5/items/11/prepared": { ...placed, prepared_count: 1 } });
    expect(await screen.findByText("Прострочено")).toBeDefined();
    fireEvent.click(screen.getByRole("checkbox", { name: "Готово: Вінок малий ×2" }));
    await waitFor(() => expect(calls.some((c) => c.method === "PUT" && c.url.endsWith("/items/11/prepared"))).toBe(true));
    expect(calls.find((c) => c.method === "PUT")!.body).toEqual({ prepared: true });
  });

  it("shows the rituals scheme with other divisions' rituals unnamed, and opens the event card", async () => {
    const day = todayIso();
    const rituals: Ritual[] = [
      { kind: "order", provider: "", contact: "", order_id: 5, date: day, start: "10:00", end: "12:00", place_id: 4, place: "Зал «Світлиця»", deceased: "Іваненко", organisation: "Філія А", status: "accepted", status_label: "Прийнято", route: ["Морг №1", "Зал «Світлиця»", "Кладовище"], cars: ["АА 1111 АА 09:00–14:00"], sum_cents: 125000, items_count: 3, prepared: "1/2", mine: true, hidden: false },
      { kind: "busy", provider: "", contact: "", order_id: 0, date: day, start: "13:00", end: "15:00", place_id: 4, place: "Зал «Світлиця»", deceased: "", organisation: "", status: "", status_label: "", route: [], cars: [], sum_cents: 0, items_count: 0, prepared: "", mine: false, hidden: true },
    ];
    renderAt("/admin/orders", { "GET /api/v1/orders/rituals": { from: day, to: day, items: rituals } });
    expect(await screen.findByText("Зайнято", { exact: false })).toBeDefined();
    fireEvent.click(screen.getByRole("button", { name: /Іваненко/ }));
    const card = await screen.findByRole("dialog");
    expect(card.textContent).toContain("Морг №1 → Зал «Світлиця» → Кладовище");
    expect(card.textContent).toContain("3 позиції");
    expect(within(card).getByRole("link", { name: "Відкрити замовлення" }).getAttribute("href")).toBe("/admin/orders/5");
  });
});

describe("contracts without transport, slots booked ahead and providers", () => {
  beforeEach(() => {
    vi.stubGlobal("matchMedia", (query: string) => ({ matches: true, media: query, addEventListener: () => undefined, removeEventListener: () => undefined }));
  });
  const later = [{ field: "booking", message: "Прощання й транспорт не обрано", later: true }];

  it("needs only the contract's own fields; the hall and the cars can follow", async () => {
    const calls = renderAt("/admin/orders/new", {
      "POST /api/v1/orders/drafts": [201, order({ problems: later })],
      "GET /api/v1/orders/5": order({ problems: later }),
      "POST /api/v1/orders/5/complete": order({ status: "placed", short: true, problems: later }),
    });
    expect(await screen.findByText(/Порожньо — буде № А-118/)).toBeDefined();
    // Who signs is not typed: the server writes the name of whoever presses «Готово».
    expect(screen.queryByRole("combobox", { name: /Підписує від виконавця/ })).toBeNull();
    expect(screen.getByText("Олена — підставиться після «Готово»")).toBeDefined();
    fireEvent.change(screen.getByRole("combobox", { name: /Звідки винос/ }), { target: { value: "МОРГ СМЕ" } });
    await waitFor(() => expect(calls.find((c) => c.method === "POST")?.body).toMatchObject({ details: { service_address: "МОРГ СМЕ", signer: "" } }));
    expect(await screen.findByText("Досить для підпису")).toBeDefined();
    fireEvent.click(screen.getByRole("button", { name: "Готово" }));
    await waitFor(() => expect(calls.find((c) => c.url.endsWith("/complete"))?.body).toEqual({ revision: 1 }));
  });

  it("asks in the desk's order and offers the usual services and goods with one press", async () => {
    const calls = renderAt("/admin/orders/new", { "POST /api/v1/orders/drafts": [201, order()], "GET /api/v1/orders/5": order() });
    await screen.findByRole("group", { name: "Часті послуги" });
    expect(screen.getAllByRole("heading", { level: 2 }).map((h) => h.textContent).slice(0, 5)).toEqual(["Замовник і померлий", "Дата, час і винос", "Послуги", "Товари", "Зал і транспорт"]);
    fireEvent.change(screen.getByRole("textbox", { name: "Причина смерті" }), { target: { value: "хвороба" } });
    fireEvent.change(screen.getByRole("textbox", { name: /Запасний контакт/ }), { target: { value: "050 000, Ірина" } });
    fireEvent.click(within(screen.getByRole("group", { name: "Часті послуги" })).getByRole("button", { name: /Оформлення залу/ }));
    await waitFor(() => expect(calls.find((c) => c.method === "POST")?.body).toMatchObject({ details: { death_cause: "хвороба", contact_reserve: "050 000, Ірина" }, items: [{ product_id: 20, quantity: 1 }] }));
    // Added: no longer offered.
    expect(screen.queryByRole("group", { name: "Часті послуги" })).toBeNull();
  });

  it("adds what is missing without a reason, and ends its reminders after a confirmation", async () => {
    const placed = order({ status: "placed", short: true, problems: later, revision: 4, placed_at: 1 });
    const calls = renderAt("/admin/orders/5", {
      "GET /api/v1/orders/5": placed,
      "POST /api/v1/orders/5/correction": { ...placed, revision: 5, problems: later },
      "POST /api/v1/orders/5/settle": { ...placed, short: false, problems: [] },
    });
    expect(await screen.findByRole("heading", { name: "Залишилось призначити: 1" })).toBeDefined();
    expect(screen.getByRole("button", { name: "Коригування" })).toBeDefined();
    fireEvent.click(screen.getByRole("button", { name: "Призначити" }));
    fireEvent.change(await screen.findByRole("textbox", { name: "Ряд" }), { target: { value: "3" } });
    fireEvent.click(screen.getByRole("button", { name: "Зберегти" }));
    await waitFor(() => expect(calls.some((c) => c.url.endsWith("/correction"))).toBe(true));
    const body = calls.find((c) => c.url.endsWith("/correction"))!.body as Record<string, unknown>;
    expect(body).toMatchObject({ details: { row: "3" }, revision: 4 });
    expect("reason" in body).toBe(false);
    fireEvent.click(await screen.findByRole("button", { name: "Більше нічого не потрібно" }));
    fireEvent.click(within(await screen.findByRole("dialog")).getByRole("button", { name: "Більше нічого не потрібно" }));
    await waitFor(() => expect(calls.some((c) => c.url.endsWith("/settle"))).toBe(true));
  });

  it("puts the provider's tag above the order, on the contract too", async () => {
    const tagged = order({ status: "placed", deceased: "Іваненко", details: { ...emptyDetails(), provider_id: 3, provider: "Служба «Спокій»", contract_no: "А-118" } });
    renderAt("/admin/orders/5", { "GET /api/v1/orders/5": tagged });
    const title = await screen.findByRole("heading", { level: 1, name: "Іваненко" });
    const tag = screen.getByText("Служба «Спокій»");
    expect(tag.compareDocumentPosition(title) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(screen.getByText(/Договір № А-118/)).toBeDefined();
    cleanup();
    renderAt("/print/order/5", { "GET /api/v1/orders/5": tagged });
    expect((await screen.findByRole("article")).firstElementChild?.textContent).toBe("Служба «Спокій»");
  });

  it("tags a draft with one press", async () => {
    const calls = renderAt("/admin/orders/5", { "GET /api/v1/orders/5": order(), "PUT /api/v1/orders/5/draft": order({ revision: 2 }) });
    fireEvent.click(await screen.findByRole("radio", { name: "Служба «Спокій»" }));
    await waitFor(() => expect((calls.find((c) => c.method === "PUT")?.body as Order | undefined)?.details.provider_id).toBe(3));
  });

  it("books a slot ahead with a hall, a time and a phone number", async () => {
    const day = todayIso();
    const made = order({ id: 9, reserved: true, details: { ...emptyDetails(), contact: "067 111" }, booking: { ritual: { place_id: 4, start: "09:30" }, delivery: null, carriers: null, same_car: false }, reservation: { place_id: 4, name: "Зал «Світлиця»", start: "09:30", end: "10:30" } });
    const calls = renderAt("/admin/orders", { "GET /api/v1/orders/rituals": { from: day, to: day, items: [] }, "POST /api/v1/orders/drafts": [201, made] });
    fireEvent.click(await screen.findByRole("button", { name: "Забронювати час" }));
    const dialog = await screen.findByRole("dialog");
    fireEvent.click(within(dialog).getByRole("button", { name: "Забронювати" }));
    expect(within(dialog).getByRole("alert").textContent).toBe("Оберіть час.");
    fireEvent.change(await within(dialog).findByRole("combobox", { name: /Зал/ }), { target: { value: "4" } });
    fireEvent.click(within(dialog).getByRole("radio", { name: "09:30" }));
    fireEvent.change(within(dialog).getByRole("textbox", { name: /Контакт/ }), { target: { value: "067 111" } });
    fireEvent.click(within(dialog).getByRole("button", { name: /^Забронювати/ }));
    expect((await screen.findByRole("link", { name: "Відкрити бронь" })).getAttribute("href")).toBe("/admin/orders/9");
    expect(calls.find((c) => c.method === "POST")!.body).toMatchObject({ reserve: true, service_date: day, booking: { ritual: { place_id: 4, start: "09:30" } }, details: { contact: "067 111" } });
    expect((calls.find((c) => c.method === "POST")!.body as { client_key: string }).client_key).toMatch(/^[0-9a-f]{32}$/);
  });

  it("keeps the hall to the day of the ritual from the form, and shows what is really kept", async () => {
    const withRitual = order({ deceased: "Іваненко", booking: { ritual: { place_id: 4, start: "09:00" }, delivery: null, carriers: null, same_car: false } });
    renderAt("/admin/orders/5", {
      "GET /api/v1/orders/5": withRitual,
      "POST /api/v1/orders/5/reserve": { ...withRitual, reserved: true, hold_until: Math.floor(Date.now() / 1000) + 90_000, reservation: { place_id: 4, name: "Зал «Світлиця»", start: "09:00", end: "10:00" } },
    });
    fireEvent.click(await screen.findByRole("button", { name: "Забронювати до дня обряду" }));
    expect(await screen.findByText("Заброньовано наперед: 09:00–10:00, Зал «Світлиця»")).toBeDefined();
    expect(screen.queryByRole("button", { name: "Забронювати на 20 хв" })).toBeNull();
  });

  it("lists slots booked ahead apart from the drafts, and marks an order without transport", async () => {
    renderAt("/admin/orders?tab=orders", {
      "GET /api/v1/orders/drafts": { items: [order({ id: 9, reserved: true, details: { ...emptyDetails(), contact: "067 111" } }), order({ id: 10, deceased: "Чернетковий" })] },
      "GET /api/v1/orders": (c: Call) => ({ from: "", to: "", items: c.url.includes("status=action") ? [order({ id: 8, status: "placed", short: true, problems: later })] : [] }),
    });
    const ahead = await screen.findByRole("region", { name: "Попередні броні" });
    expect(within(ahead).getByText("067 111")).toBeDefined();
    expect(within(screen.getByRole("region", { name: "Чернетки" })).queryByText("067 111")).toBeNull();
    expect(await screen.findByText("Призначити транспорт")).toBeDefined();
  });

  it("shows an entry without an order to open, and one without a hall", async () => {
    const day = todayIso();
    const base = { date: day, organisation: "", status: "", route: [], cars: [], sum_cents: 0, items_count: 0, prepared: "", mine: true, hidden: false, contact: "", provider: "" };
    const rituals: Ritual[] = [
      { ...base, kind: "transport", order_id: 0, start: "10:00", end: "11:00", place_id: 4, place: "Зал «Світлиця»", deceased: "Сидоренко", status_label: "Прийнято" },
      { ...base, kind: "reservation", order_id: 9, start: "10:00", end: "11:00", place_id: 0, place: "", deceased: "067 111", provider: "Служба «Спокій»", status_label: "Попередня бронь" },
    ];
    renderAt("/admin/orders", { "GET /api/v1/orders/rituals": { from: day, to: day, items: rituals } });
    fireEvent.click(await screen.findByRole("button", { name: /Сидоренко/ }));
    expect(within(await screen.findByRole("dialog")).queryByRole("link")).toBeNull();
    fireEvent.click(within(screen.getByRole("dialog")).getAllByRole("button", { name: "Закрити" })[0]);
    expect(await screen.findByText("Без залу")).toBeDefined();
    fireEvent.click(screen.getByRole("button", { name: /067 111/ }));
    const card = await screen.findByRole("dialog");
    expect(card.textContent).toContain("Служба «Спокій»");
    expect(within(card).getByRole("link", { name: "Відкрити бронь" }).getAttribute("href")).toBe("/admin/orders/9");
  });
});

describe("the contract", () => {
  it("fills the contract's general fields on the form (autosaved with the draft)", async () => {
    const calls = renderAt("/admin/orders/5", { "GET /api/v1/orders/5": order({ deceased: "Іваненко" }), "PUT /api/v1/orders/5/draft": order({ revision: 2 }) });
    fireEvent.change(await screen.findByRole("textbox", { name: /Замовник \(ПІБ\)/ }), { target: { value: "Іваненко Олена" } });
    fireEvent.click(screen.getByRole("button", { name: "Додати стрічку" }));
    fireEvent.change(screen.getByRole("textbox", { name: "Стрічка 1" }), { target: { value: "Від дружини" } });
    await waitFor(() => {
      const put = calls.filter((c) => c.method === "PUT").pop();
      expect((put?.body as { details?: { customer: string; ribbons: string[] } })?.details).toMatchObject({ customer: "Іваненко Олена", ribbons: ["Від дружини"] });
    });
  });

  it("takes the amount of a position without a fixed price and sends it with the line", async () => {
    const line = { id: 31, kind: "service" as const, product_id: 21, name: "Доплата", unit_price_cents: 0, quantity: 1, ready_by: "", prepared_at: 0, prepared_by: "", sum_cents: 0, catalog_price_cents: null, free_price: true, due: "", overdue: false };
    const calls = renderAt("/admin/orders/5", { "GET /api/v1/orders/5": order({ items: [line] }), "PUT /api/v1/orders/5/draft": order({ items: [line], revision: 2 }) });
    const field = (await screen.findByRole("textbox", { name: "Сума, грн: Доплата" })) as HTMLInputElement;
    fireEvent.change(field, { target: { value: "1250,50" } });
    expect(field.value).toBe("1250,50");
    await waitFor(() => {
      const put = calls.filter((c) => c.method === "PUT").pop();
      expect((put?.body as { items?: unknown[] })?.items).toEqual([{ id: 31, product_id: 21, quantity: 1, ready_by: "", unit_price_cents: 125050 }]);
    });
    fireEvent.blur(field);
    expect(field.value).toBe("1250.50");
  });

  it("shows whether a placed order is paid", async () => {
    renderAt("/admin/orders/5", { "GET /api/v1/orders/5": order({ status: "placed" }) });
    expect(await screen.findByText("Не оплачено")).toBeDefined();
    cleanup();
    renderAt("/admin/orders/5", { "GET /api/v1/orders/5": order({ status: "placed", details: { ...emptyDetails(), payment: "cash" } }) });
    expect(await screen.findByText("Оплачено")).toBeDefined();
  });

  it("prints the filled contract: parties, lines, sum in words, ribbons, payment", async () => {
    const placed = order({
      status: "placed",
      deceased: "Іваненко Петро Іванович",
      placed_at: Math.floor(new Date("2026-12-19T12:00:00").getTime() / 1000),
      service_date: "2026-12-20",
      details: { ...emptyDetails(), customer: "Іваненко Олена", cemetery_id: 7, cemetery: "Байкове кладовище", cemetery_address: "вул. Байкова, 6", row: "3", ribbons: ["Від дружини", "Від дітей"], payment: "cash", receipt_no: "127" },
      items: [
        { id: 11, kind: "goods", product_id: 1, name: "Вінок малий", unit_price_cents: 1245000, quantity: 1, ready_by: "", prepared_at: 0, prepared_by: "", sum_cents: 1245000, catalog_price_cents: 1245000, due: "", overdue: false },
      ],
      sum_cents: 1245000,
      transport: { status: "accepted", status_label: "Прийнято", ritual: { place_id: 4, name: "Зал «Світлиця»", start: "10:00", end: "12:00" }, delivery: null, carriers: { from: "Зал «Світлиця»", to: "Байкове кладовище", start: "12:00", end: "13:00", car_id: 1, plate: "АА 1111 АА", car_label: "" }, changes: [], needs_action: false, note: "" },
    });
    renderAt("/print/order/5", { "GET /api/v1/orders/5": placed });
    const doc = await screen.findByRole("article");
    const text = doc.textContent ?? "";
    expect(text).toContain("ДОГОВІР-ЗАМОВЛЕННЯ");
    expect(text).toContain("Іваненко Олена");
    expect(text).toContain("Іваненко Петро Іванович");
    expect(text).toContain("Байкове кладовище");
    expect(text).toContain("вул. Байкова, 6");
    expect(text).toContain("Вінок малий");
    expect(text).toContain("дванадцять тисяч чотириста п’ятдесят гривень 00 копійок");
    expect(text).toContain("Зал «Світлиця»"); // п. 5 from the booking
    expect(text).toContain("127");
    expect(within(doc).getAllByRole("listitem").map((li) => li.textContent)).toEqual(["Від дружини", "Від дітей"]);
    expect(text).not.toContain("ЧЕРНЕТКА");
    expect(screen.getByRole("button", { name: "Друкувати" })).toBeDefined();
    expect(text).toContain("Розмір могили: стандартний.");
    expect(text).toContain("Всього:");
  });

  it("prints the contract number, the grave, the signer and offers the Excel file", async () => {
    const placed = order({
      status: "placed",
      details: { ...emptyDetails(), contract_no: "1335", grave_size: "дитячий", burial_kind: "закопування урни з прахом", signer: "Т.П.Люлько", provider_id: 3, provider: "Служба «Спокій»" },
    });
    renderAt("/print/order/5", { "GET /api/v1/orders/5": placed });
    const doc = await screen.findByRole("article");
    const text = doc.textContent ?? "";
    expect(within(doc).getByRole("heading").textContent).toContain("№ 1335");
    expect(text).toContain("Розмір могили: дитячий.");
    expect(text).toContain("Вид поховання: закопування урни з прахом.");
    expect(text).toContain("Т.П.Люлько");
    // A private service's order is tagged with its name above everything else.
    expect(doc.firstElementChild?.textContent).toBe("Служба «Спокій»");
    // Empty numbered lines of the services table to fill by hand.
    expect(within(doc).getAllByRole("row").map((r) => r.firstElementChild?.textContent)).toEqual(["№ з/п", "1", "2", "3", "4", "5", "Всього:"]);
    expect(screen.getByRole("link", { name: "Завантажити Excel" }).getAttribute("href")).toBe("/api/v1/orders/5/contract.xlsx");
  });

  it("offers printing on the order card", async () => {
    renderAt("/admin/orders/5", { "GET /api/v1/orders/5": order({ status: "placed", deceased: "Іваненко" }) });
    expect((await screen.findByRole("link", { name: "Друкувати договір" })).getAttribute("href")).toBe("/print/order/5");
  });
});
