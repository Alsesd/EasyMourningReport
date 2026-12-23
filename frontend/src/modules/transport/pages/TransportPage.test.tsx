import { describe, it, expect, beforeEach, afterEach, vi } from "vitest";
import { render, screen, fireEvent, waitFor, within } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import TransportPage from "./TransportPage";
import { transportApi } from "@/modules/transport/api";
import { AuthProvider } from "@/platform/auth/AuthContext";
import type { SessionDTO, TransportOrderDTO } from "@/platform/api/types";
import { ModuleRegistryContext, type AppModule } from "@/platform/modules";
import { shiftDay, todayIso } from "@/platform/i18n";
import type { Car, Place, Schedule } from "@/modules/transport/types";

const car = (id: number, display: string, over: Partial<Car> = {}): Car => ({ id, plate: display.replace(/ /g, ""), display, nonstandard: false, label: "", active: true, ...over });
const fleet = [car(1, "АА 1111 АА", { label: "Мерседес" }), car(2, "КК 7777 КК"), car(3, "ВС 5555 ВС")];
const place = (id: number, kind: Place["kind"], name: string, active = true): Place => ({ id, kind, name, address: "", note: "", active });
const places = [place(4, "mourning_house", "Зал «Світлиця»"), place(5, "morgue", "Морг №1"), place(7, "cemetery", "Байкове кладовище"), place(8, "cemetery", "Старе кладовище", false)];
const emptySchedule = (from = todayIso()): Schedule => ({ from, to: from, trip_minutes: 120, ritual_minutes: 60, resources: [], bookings: [] });
const final = { kind: "cemetery" as const, place_id: 7, place: "Байкове кладовище" };

/** Choose the cemetery of the carrying part. */
function pickCemetery(id = "7") {
  fireEvent.change(screen.getByLabelText("Яке кладовище"), { target: { value: id } });
}

/** Choose a car in a fleet combobox by its plate. */
function pickCar(label: string | RegExp, plate: string, index = 0) {
  const box = screen.getAllByRole("combobox", { name: label })[index];
  fireEvent.focus(box);
  fireEvent.click(screen.getAllByRole("option").find((o) => o.textContent?.includes(plate))!);
}

/** The delivery part every desk fills: time, departure, destination. */
function fillDelivery(deceased = "Петренко П. П.") {
  fireEvent.change(screen.getByLabelText("Прізвище та ініціали померлого"), { target: { value: deceased } });
  fireEvent.change(screen.getByLabelText("Звідки забирає"), { target: { value: "вул. Квітуча, 5" } });
  fireEvent.change(screen.getByLabelText("Час доставки"), { target: { value: "0930" } });
  fireEvent.change(screen.getByLabelText("Кінцевий пункт"), { target: { value: "Кладовище №2" } });
}

const base: SessionDTO = {
  user_id: 1, login: "desk", full_name: "Оксана", organisation: { id: 3, name: "Філія А" },
  roles: ["Стіл"], permissions: ["transport.orders.create"], modules: ["transport"], period: "2026-11",
};
const dispatcher: SessionDTO = { ...base, user_id: 2, login: "boss", organisation: null, permissions: ["transport.orders.manage"] };

const order = (over: Partial<TransportOrderDTO>): TransportOrderDTO => ({
  id: 1, organisation: { id: 3, name: "Філія А" }, service_date: todayIso(), deceased: "Іваненко І. І.", notes: "", same_car: false, military: false,
  status: "submitted", reply_note: "", delivery: { car_number: "АА 1111 АА", departure: "вул. Квітуча, 5", time: "09:30", destination: "Морг", stops: [] },
  carriers: null, sort_time: "09:30", submitted_by: "Оксана", created_at: "", updated_at: "", can_edit: true, next_statuses: [], events: [], ritual: null, trip_minutes: 120, car_bookings: [], can_override: false, ...over,
});

function page(session: SessionDTO, url = "/", modules: AppModule[] = []) {
  vi.stubGlobal("fetch", vi.fn(() => Promise.resolve({ ok: true, status: 200, json: () => Promise.resolve(session) })));
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return (
    <QueryClientProvider client={client}>
      <AuthProvider>
        <ModuleRegistryContext.Provider value={modules}>
          <MemoryRouter initialEntries={[url]}>
            <TransportPage />
          </MemoryRouter>
        </ModuleRegistryContext.Provider>
      </AuthProvider>
    </QueryClientProvider>
  );
}

const renderPage = (session: SessionDTO, url?: string) => render(page(session, url));

describe("TransportPage", () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    vi.spyOn(transportApi, "days").mockResolvedValue([]);
    vi.spyOn(transportApi, "cars").mockResolvedValue({ items: fleet });
    vi.spyOn(transportApi, "places").mockResolvedValue({ items: places });
    vi.spyOn(transportApi, "schedule").mockResolvedValue(emptySchedule());
  });
  afterEach(() => vi.unstubAllGlobals());

  it("distinguishes a failed load from a day without orders", async () => {
    vi.spyOn(transportApi, "orders").mockRejectedValueOnce(new Error("Недоступно")).mockResolvedValue([]);
    renderPage(base);
    await screen.findByText("Недоступно");
    const empty = "На цей день ваш підрозділ ще не подав замовлень.";
    expect(screen.queryByText(empty)).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Спробувати знову" }));
    expect(await screen.findByText(empty)).toBeDefined();
  });

  it("opens the order a notification points to, on its own day", async () => {
    const day = shiftDay(todayIso(), 9);
    const asked = order({ id: 7, service_date: day, deceased: "Потрібний" });
    const one = vi.spyOn(transportApi, "order").mockResolvedValue(asked);
    vi.spyOn(transportApi, "orders").mockImplementation((q) => Promise.resolve(q.date === day ? [order({ id: 6, service_date: day, deceased: "Інший" }), asked] : []));
    renderPage(dispatcher, "/admin/transport?tab=orders&order=7");
    const card = await screen.findByRole("article", { name: /Потрібний/ });
    await waitFor(() => expect(document.activeElement).toBe(card));
    expect(one).toHaveBeenCalledTimes(1);
  });

  it("shows a desk its orders in time order with delivery and carriers together", async () => {
    vi.spyOn(transportApi, "orders").mockResolvedValue([
      order({ id: 1, deceased: "Ранній", sort_time: "08:30", carriers: { car_number: "АА 1111 АА", departure: "Морг", count: 6, time: "08:30", cemetery_number: "", stops: ["Церква"], final, time_from_ritual: false } }),
      order({ id: 2, deceased: "Пізній", sort_time: "12:00", status: "accepted", reply_note: "Авто виїде о 11:20", can_edit: false }),
    ]);
    renderPage(base);
    const early = await screen.findByRole("article", { name: /Ранній/ });
    expect(within(early).getByRole("region", { name: "Доставка" })).toBeDefined();
    expect(within(early).getByRole("region", { name: "Винос" })).toBeDefined();
    expect(within(early).getByText(/Церква/)).toBeDefined();
    expect(within(early).getByText("Кладовище: Байкове кладовище")).toBeDefined();
    expect(within(early).getByRole("button", { name: /Скасувати замовлення/ })).toBeDefined();
    const late = screen.getByRole("article", { name: /Пізній/ });
    expect(within(late).getByText("Прийнято")).toBeDefined();
    expect(within(late).getByText("Авто виїде о 11:20")).toBeDefined();
    expect(within(late).queryByRole("button", { name: /Скасувати замовлення/ })).toBeNull();
    // Chronological: the early order comes first in the document.
    const articles = screen.getAllByRole("article").map((a) => a.getAttribute("aria-label"));
    expect(articles[0]).toContain("Ранній");
  });

  it("a desk creates an order through the form and sees the validation first", async () => {
    vi.spyOn(transportApi, "orders").mockResolvedValue([]);
    const create = vi.spyOn(transportApi, "create").mockResolvedValue(order({}));
    renderPage(base);
    fireEvent.click(await screen.findByRole("button", { name: /Нове замовлення/ }));
    await screen.findByLabelText("Прізвище та ініціали померлого");
    fireEvent.click(screen.getByRole("button", { name: "Надіслати" }));
    // Everything that is wrong at once, not one problem per attempt.
    const alert = (await screen.findByRole("alert")).textContent;
    expect(alert).toMatch(/Прізвище та ініціали померлого/);
    expect(alert).toMatch(/Оберіть автомобіль/);
    expect(alert).toMatch(/Доставка.*Звідки забирає/);
    expect(create).not.toHaveBeenCalled();

    fillDelivery();
    // The car is required for an order: nothing is sent without one.
    expect(screen.getByRole("combobox", { name: "Автомобіль" }).getAttribute("aria-required")).toBe("true");
    fireEvent.click(screen.getByRole("button", { name: "Надіслати" }));
    expect((await screen.findByRole("alert")).textContent).toMatch(/Оберіть автомобіль/);
    expect(create).not.toHaveBeenCalled();
    pickCar("Автомобіль", "АА 1111 АА");
    fireEvent.click(screen.getByRole("button", { name: "Надіслати" }));
    await waitFor(() => expect(create).toHaveBeenCalledTimes(1));
    expect(create.mock.calls[0][0]).toMatchObject({
      deceased: "Петренко П. П.",
      carriers: null,
      delivery: { car_id: 1, car_number: "АА 1111 АА", departure: "вул. Квітуча, 5", time: "09:30", destination: "Кладовище №2" },
    });
  });

  it("sends a desk that takes client orders to «Замовлення» before it books the same funeral twice", async () => {
    vi.spyOn(transportApi, "orders").mockResolvedValue([]);
    const orders = [{ id: "orders", permissions: [], admin: [], clientOrders: { to: "/admin/orders/new", label: "Нове замовлення клієнта", permissions: ["orders.create"] } }] as unknown as AppModule[];
    const { unmount } = render(page(base, "/", orders));
    fireEvent.click(await screen.findByRole("button", { name: /Нове замовлення/ }));
    await screen.findByLabelText("Прізвище та ініціали померлого");
    expect(screen.queryByRole("link", { name: "Нове замовлення клієнта" })).toBeNull();
    unmount();
    render(page({ ...base, permissions: ["transport.orders.create", "orders.create"] }, "/", orders));
    fireEvent.click(await screen.findByRole("button", { name: /Нове замовлення/ }));
    expect((await screen.findByRole("link", { name: "Нове замовлення клієнта" })).getAttribute("href")).toBe("/admin/orders/new");
  });

  it("asks for the car once and sends it from the fleet", async () => {
    vi.spyOn(transportApi, "orders").mockResolvedValue([]);
    const create = vi.spyOn(transportApi, "create").mockResolvedValue(order({}));
    renderPage(base);
    fireEvent.click(await screen.findByRole("button", { name: /Нове замовлення/ }));
    await screen.findByLabelText("Прізвище та ініціали померлого");
    fireEvent.click(screen.getAllByRole("switch", { name: "Винос" })[0]);
    // One car field, whatever parts are on; no car-number text boxes at all.
    expect(screen.getAllByRole("combobox", { name: /Автомобіль/ })).toHaveLength(1);
    expect(screen.queryByLabelText(/Номер авто/)).toBeNull();
    pickCar("Автомобіль", "АА 1111 АА");
    fillDelivery();
    fireEvent.change(screen.getByLabelText("Час виносу (час авто)"), { target: { value: "1130" } });
    // One car, one block: from the pickup to the cemetery (the carrying trip is 2 hours).
    expect(screen.getByText("Авто буде зайняте 09:30–13:30")).toBeDefined();
    pickCemetery();
    fireEvent.click(screen.getAllByRole("button", { name: "Додати зупинку" })[1]); // the carrying's
    fireEvent.change(screen.getByLabelText("Зупинка 1"), { target: { value: "Церква" } });
    fireEvent.click(screen.getByRole("button", { name: "Надіслати" }));
    await waitFor(() => expect(create).toHaveBeenCalledTimes(1));
    // The same car carries from where the delivery ended; the desk typed neither again.
    expect(create.mock.calls[0][0]).toMatchObject({
      delivery: { car_id: 1, car_number: "АА 1111 АА", departure: "вул. Квітуча, 5", destination: "Кладовище №2" },
      ritual: null,
      carriers: { car_id: 1, car_number: "АА 1111 АА", departure: "Кладовище №2", time: "11:30", stops: ["Церква"], final: { kind: "cemetery", place_id: 7 } },
    });
  });

  it.each(["cars", "places"] as const)("says that the %s list failed to load and offers a retry, not an empty list", async (list) => {
    vi.spyOn(transportApi, "orders").mockResolvedValue([]);
    vi.spyOn(transportApi, list).mockRejectedValueOnce(new Error("Сервер недоступний"));
    renderPage(base);
    fireEvent.click(await screen.findByRole("button", { name: /Нове замовлення/ }));
    const dialog = await screen.findByRole("dialog");
    const alert = await within(dialog).findByRole("alert");
    expect(alert.textContent).toContain("Сервер недоступний");
    expect(screen.queryByLabelText("Прізвище та ініціали померлого")).toBeNull();
    fireEvent.click(within(alert).getByRole("button", { name: "Спробувати знову" }));
    expect(await screen.findByLabelText("Прізвище та ініціали померлого")).toBeDefined();
    pickCar("Автомобіль", "АА 1111 АА");
  });

  it("shows the carriers' own car and departure only when it is not the same car", async () => {
    vi.spyOn(transportApi, "orders").mockResolvedValue([]);
    const create = vi.spyOn(transportApi, "create").mockResolvedValue(order({}));
    renderPage(base);
    fireEvent.click(await screen.findByRole("button", { name: /Нове замовлення/ }));
    await screen.findByLabelText("Прізвище та ініціали померлого");
    fireEvent.click(screen.getAllByRole("switch", { name: "Винос" })[0]);
    expect((screen.getByRole("switch", { name: "Той самий автомобіль" }) as HTMLInputElement).checked).toBe(true);
    expect(screen.queryByRole("combobox", { name: "Автомобіль для виносу" })).toBeNull();
    expect(screen.queryByLabelText("Звідки забирає винос")).toBeNull();
    fireEvent.click(screen.getByRole("switch", { name: "Той самий автомобіль" }));
    pickCar("Автомобіль", "АА 1111 АА");
    pickCar("Автомобіль для виносу", "КК 7777 КК");
    fillDelivery();
    fireEvent.change(screen.getByLabelText("Звідки забирає винос"), { target: { value: "Морг" } });
    fireEvent.change(screen.getByLabelText("Час виносу (час авто)"), { target: { value: "1130" } });
    // Two cars: each holds its own trip.
    expect(screen.getByText("Авто доставки буде зайняте 09:30–11:30; авто виносу — 11:30–13:30")).toBeDefined();
    fireEvent.click(screen.getByRole("radio", { name: "Кремація (морг)" }));
    fireEvent.change(screen.getByLabelText("Який морг (кремація)"), { target: { value: "5" } });
    fireEvent.click(screen.getByRole("button", { name: "Надіслати" }));
    await waitFor(() => expect(create).toHaveBeenCalledTimes(1));
    expect(create.mock.calls[0][0]).toMatchObject({
      delivery: { car_id: 1 },
      carriers: { car_id: 2, car_number: "КК 7777 КК", departure: "Морг", stops: [], final: { kind: "cremation", place_id: 5 } },
    });
  });

  it("marks an order as military and shows the server's busy-car message", async () => {
    vi.spyOn(transportApi, "orders").mockResolvedValue([]);
    const create = vi
      .spyOn(transportApi, "create")
      .mockRejectedValueOnce(new Error("Авто ВС 5555 ВС уже зайняте: 09:30–11:30. Оберіть інший час або авто."))
      .mockResolvedValueOnce(order({ military: true }));
    renderPage(base);
    fireEvent.click(await screen.findByRole("button", { name: /Нове замовлення/ }));
    await screen.findByLabelText("Прізвище та ініціали померлого");
    pickCar("Автомобіль", "ВС 5555 ВС");
    fillDelivery();
    fireEvent.click(screen.getByRole("button", { name: "Надіслати" }));
    expect((await screen.findByRole("alert")).textContent).toMatch(/уже зайняте/);
    expect(create.mock.calls[0][0].military).toBe(false);

    fireEvent.click(screen.getByRole("switch", { name: "Військове замовлення" }));
    fireEvent.click(screen.getByRole("button", { name: "Надіслати" }));
    await waitFor(() => expect(create).toHaveBeenCalledTimes(2));
    expect(create.mock.calls[1][0].military).toBe(true);
  });

  it("shows a military badge and lets the desk edit an order whose car was taken", async () => {
    vi.spyOn(transportApi, "orders").mockResolvedValue([
      order({ id: 1, deceased: "Військовий", military: true, can_edit: false }),
      order({ id: 2, deceased: "Знятий", status: "bumped", reply_note: "Авто знято під військове замовлення.", can_edit: true }),
    ]);
    renderPage(base);
    const mil = await screen.findByRole("article", { name: /Військовий/ });
    expect(within(mil).getByText("Військове")).toBeDefined();
    const bumped = await screen.findByRole("article", { name: /Знятий/ });
    expect(within(bumped).getByText("Авто знято")).toBeDefined();
    expect(within(bumped).getByText(/Авто знято під військове/)).toBeDefined();
    expect(within(bumped).getByRole("button", { name: /Змінити|Редагувати/ })).toBeDefined();
  });

  it("a dispatcher replies with a status and a note", async () => {
    vi.spyOn(transportApi, "orders").mockResolvedValue([order({ can_edit: false, next_statuses: ["accepted", "rejected"] })]);
    const setStatus = vi.spyOn(transportApi, "setStatus").mockResolvedValue(order({ status: "accepted" }));
    renderPage(dispatcher);
    const card = await screen.findByRole("article", { name: /Іваненко/ });
    expect(within(card).getByText(/Філія А/)).toBeDefined();
    expect(within(card).queryByRole("button", { name: /Скасувати замовлення/ })).toBeNull();
    fireEvent.click(within(card).getByRole("button", { name: "Прийняти" }));
    fireEvent.change(await screen.findByLabelText(/Відповідь підрозділу/), { target: { value: "Виїде о 8:40" } });
    fireEvent.click(screen.getByRole("button", { name: "Застосувати" }));
    await waitFor(() => expect(setStatus).toHaveBeenCalledWith(1, "accepted", "Виїде о 8:40"));
  });

  it("requires a reason to reject", async () => {
    vi.spyOn(transportApi, "orders").mockResolvedValue([order({ can_edit: false, next_statuses: ["accepted", "rejected"] })]);
    const setStatus = vi.spyOn(transportApi, "setStatus").mockResolvedValue(order({ status: "rejected" }));
    renderPage(dispatcher);
    fireEvent.click(await screen.findByRole("button", { name: "Відхилити" }));
    fireEvent.click(await screen.findByRole("button", { name: "Застосувати" }));
    expect(setStatus).not.toHaveBeenCalled();
    fireEvent.change(screen.getByLabelText(/Причина/), { target: { value: "Немає вільних авто" } });
    fireEvent.click(screen.getByRole("button", { name: "Застосувати" }));
    await waitFor(() => expect(setStatus).toHaveBeenCalledWith(1, "rejected", "Немає вільних авто"));
  });

  it("asks in a Ukrainian dialog before cancelling and then cancels", async () => {
    vi.spyOn(transportApi, "orders").mockResolvedValue([order({})]);
    const cancel = vi.spyOn(transportApi, "cancel").mockResolvedValue(order({ status: "cancelled", can_edit: false }));
    const nativeConfirm = vi.fn(() => true);
    vi.stubGlobal("confirm", nativeConfirm);
    renderPage(base);
    const card = await screen.findByRole("article", { name: /Іваненко/ });
    fireEvent.click(within(card).getByRole("button", { name: /Скасувати замовлення/ }));
    const dialog = await screen.findByRole("dialog");
    expect(cancel).not.toHaveBeenCalled();
    fireEvent.click(within(dialog).getByRole("button", { name: "Скасувати замовлення" }));
    await waitFor(() => expect(cancel).toHaveBeenCalledWith(1));
    expect(nativeConfirm).not.toHaveBeenCalled();
  });

  it("a dispatcher names the bearers of the ordered crew", async () => {
    const carrying = order({
      can_edit: false,
      carriers: { car_number: "АА 1111 АА", departure: "Морг", count: 4, time: "12:00", cemetery_number: "", stops: ["Церква"], bearers: [], final, time_from_ritual: false },
    });
    vi.spyOn(transportApi, "orders").mockResolvedValue([carrying]);
    const setBearers = vi.spyOn(transportApi, "setBearers").mockResolvedValue(carrying);
    renderPage(dispatcher);
    const card = await screen.findByRole("article", { name: /Іваненко/ });
    expect(within(card).getByText("Носіїв ще не призначено")).toBeDefined();
    fireEvent.click(within(card).getByRole("button", { name: /Призначити носіїв/ }));
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getAllByRole("textbox")).toHaveLength(4); // one field per man of the crew
    fireEvent.change(within(dialog).getByLabelText("Носій 1"), { target: { value: "Петренко О." } });
    fireEvent.change(within(dialog).getByLabelText("Носій 2"), { target: { value: "Коваль І." } });
    fireEvent.click(within(dialog).getByRole("button", { name: "Зберегти" }));
    await waitFor(() => expect(setBearers).toHaveBeenCalledWith(1, ["Петренко О.", "Коваль І."]));
  });

  it("a desk offers only crews of 4 or 6", async () => {
    vi.spyOn(transportApi, "orders").mockResolvedValue([]);
    renderPage(base);
    fireEvent.click(await screen.findByRole("button", { name: /Нове замовлення/ }));
    const toggle = (await screen.findAllByRole("switch", { name: "Винос" }))[0];
    fireEvent.click(toggle);
    const select = (await screen.findByLabelText("Бригада виносу")) as HTMLSelectElement;
    expect([...select.options].map((o) => o.value)).toEqual(["4", "6"]);
  });

  it("requires the final point of the carrying; stops are optional; inactive cemeteries are not offered", async () => {
    vi.spyOn(transportApi, "orders").mockResolvedValue([]);
    const create = vi.spyOn(transportApi, "create").mockResolvedValue(order({}));
    renderPage(base);
    fireEvent.click(await screen.findByRole("button", { name: /Нове замовлення/ }));
    fireEvent.change(await screen.findByLabelText("Прізвище та ініціали померлого"), { target: { value: "Петренко П. П." } });
    fireEvent.click(screen.getAllByRole("switch", { name: "Доставка" })[0]); // delivery off
    fireEvent.click(screen.getAllByRole("switch", { name: "Винос" })[0]); // bearers on
    pickCar("Автомобіль", "ВС 5555 ВС");
    fireEvent.change(screen.getByLabelText("Звідки забирає винос"), { target: { value: "Морг" } });
    fireEvent.change(screen.getByLabelText("Час виносу (час авто)"), { target: { value: "1130" } });
    const cemeteries = [...(screen.getByLabelText("Яке кладовище") as HTMLSelectElement).options].map((o) => o.textContent);
    expect(cemeteries).toEqual(["Оберіть кладовище", "Байкове кладовище"]);
    expect(screen.queryByLabelText("Кладовище №")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Надіслати" }));
    expect((await screen.findByRole("alert")).textContent).toMatch(/кладовище або морг/);
    expect(create).not.toHaveBeenCalled();
    pickCemetery();
    fireEvent.click(screen.getByRole("button", { name: "Надіслати" }));
    await waitFor(() => expect(create).toHaveBeenCalledTimes(1));
    expect(create.mock.calls[0][0]).toMatchObject({
      delivery: null,
      carriers: { car_id: 3, car_number: "ВС 5555 ВС", departure: "Морг", count: 6, time: "11:30", stops: [], final: { kind: "cemetery", place_id: 7 } },
    });
  });

  it("a ritual takes the hall for an hour and the carrying leaves right after it, in the same car", async () => {
    vi.spyOn(transportApi, "orders").mockResolvedValue([]);
    const create = vi.spyOn(transportApi, "create").mockResolvedValue(order({}));
    renderPage(base);
    fireEvent.click(await screen.findByRole("button", { name: /Нове замовлення/ }));
    await screen.findByLabelText("Прізвище та ініціали померлого");
    pickCar("Автомобіль", "АА 1111 АА");
    fireEvent.change(screen.getByLabelText("Прізвище та ініціали померлого"), { target: { value: "Петренко П. П." } });
    fireEvent.change(screen.getByLabelText("Звідки забирає"), { target: { value: "вул. Квітуча, 5" } });
    fireEvent.change(screen.getByLabelText("Час доставки"), { target: { value: "0900" } });
    fireEvent.click(screen.getByRole("switch", { name: "Прощання" }));
    const hall = screen.getByLabelText("Де прощання") as HTMLSelectElement;
    expect([...hall.querySelectorAll("optgroup")].map((g) => g.label)).toEqual(["Зали прощання", "Морги"]);
    fireEvent.change(hall, { target: { value: "4" } });
    // An empty delivery destination becomes the hall.
    expect((screen.getByLabelText("Кінцевий пункт") as HTMLInputElement).value).toBe("Зал «Світлиця»");
    fireEvent.change(screen.getByLabelText("Початок прощання"), { target: { value: "0830" } });
    fireEvent.click(screen.getAllByRole("switch", { name: "Винос" })[0]);
    // No carrying time of its own: it follows the ritual.
    expect(screen.queryByLabelText("Час виносу (час авто)")).toBeNull();
    expect(screen.getByText("Звідки: Зал «Світлиця»")).toBeDefined();
    pickCemetery();
    fireEvent.click(screen.getByRole("button", { name: "Надіслати" }));
    expect((await screen.findByRole("alert")).textContent).toMatch(/раніше, ніж авто забере померлого \(09:00\)/);
    expect(create).not.toHaveBeenCalled();
    fireEvent.change(screen.getByLabelText("Початок прощання"), { target: { value: "1000" } });
    expect(screen.getByText("Триває 1 год: до 11:00")).toBeDefined();
    expect(screen.getByText("Винос о 11:00 — одразу після прощання")).toBeDefined();
    expect(screen.getByText("Авто буде зайняте 09:00–13:00")).toBeDefined();
    fireEvent.click(screen.getByRole("button", { name: "Надіслати" }));
    await waitFor(() => expect(create).toHaveBeenCalledTimes(1));
    expect(create.mock.calls[0][0]).toMatchObject({
      delivery: { car_id: 1, time: "09:00", destination: "Зал «Світлиця»" },
      ritual: { place_id: 4, time: "10:00" },
      carriers: { car_id: 1, departure: "Зал «Світлиця»", time: "11:00", final: { kind: "cemetery", place_id: 7 } },
    });
  });

  it("the delivery destination follows the ritual place until it is typed by hand", async () => {
    vi.spyOn(transportApi, "orders").mockResolvedValue([]);
    const create = vi.spyOn(transportApi, "create").mockResolvedValue(order({}));
    renderPage(base);
    fireEvent.click(await screen.findByRole("button", { name: /Нове замовлення/ }));
    await screen.findByLabelText("Прізвище та ініціали померлого");
    pickCar("Автомобіль", "АА 1111 АА");
    fireEvent.change(screen.getByLabelText("Прізвище та ініціали померлого"), { target: { value: "Петренко П. П." } });
    fireEvent.change(screen.getByLabelText("Звідки забирає"), { target: { value: "вул. Квітуча, 5" } });
    fireEvent.change(screen.getByLabelText("Час доставки"), { target: { value: "0900" } });
    fireEvent.click(screen.getByRole("switch", { name: "Прощання" }));
    const destination = () => (screen.getByLabelText("Кінцевий пункт") as HTMLInputElement).value;
    fireEvent.change(screen.getByLabelText("Де прощання"), { target: { value: "4" } });
    expect(destination()).toBe("Зал «Світлиця»");
    fireEvent.change(screen.getByLabelText("Де прощання"), { target: { value: "5" } });
    expect(destination()).toBe("Морг №1");
    // A destination typed by hand stays when the place changes.
    fireEvent.change(screen.getByLabelText("Кінцевий пункт"), { target: { value: "Церква Покрови" } });
    fireEvent.change(screen.getByLabelText("Де прощання"), { target: { value: "4" } });
    expect(destination()).toBe("Церква Покрови");
    // Back to the place's own name: it follows the place again.
    fireEvent.change(screen.getByLabelText("Кінцевий пункт"), { target: { value: "Зал «Світлиця»" } });
    fireEvent.change(screen.getByLabelText("Де прощання"), { target: { value: "5" } });
    expect(destination()).toBe("Морг №1");
    fireEvent.change(screen.getByLabelText("Початок прощання"), { target: { value: "1000" } });
    fireEvent.click(screen.getByRole("button", { name: "Надіслати" }));
    await waitFor(() => expect(create).toHaveBeenCalledTimes(1));
    expect(create.mock.calls[0][0]).toMatchObject({ delivery: { destination: "Морг №1" }, ritual: { place_id: 5 } });
  });

  it("a ritual at 23:00 with carriers is refused before sending and never shows «24:00»", async () => {
    vi.spyOn(transportApi, "orders").mockResolvedValue([]);
    const create = vi.spyOn(transportApi, "create").mockResolvedValue(order({}));
    renderPage(base);
    fireEvent.click(await screen.findByRole("button", { name: /Нове замовлення/ }));
    await screen.findByLabelText("Прізвище та ініціали померлого");
    pickCar("Автомобіль", "АА 1111 АА");
    fireEvent.change(screen.getByLabelText("Прізвище та ініціали померлого"), { target: { value: "Петренко П. П." } });
    fireEvent.change(screen.getByLabelText("Звідки забирає"), { target: { value: "вул. Квітуча, 5" } });
    fireEvent.change(screen.getByLabelText("Час доставки"), { target: { value: "2000" } });
    fireEvent.click(screen.getByRole("switch", { name: "Прощання" }));
    fireEvent.change(screen.getByLabelText("Де прощання"), { target: { value: "4" } });
    fireEvent.change(screen.getByLabelText("Початок прощання"), { target: { value: "2300" } });
    fireEvent.click(screen.getAllByRole("switch", { name: "Винос" })[0]);
    pickCemetery();
    expect(screen.queryByText(/Винос о 24:00/)).toBeNull();
    expect(screen.queryByText(/наступного дня/)).toBeNull();
    expect(screen.getAllByText(/має бути до півночі/).length).toBeGreaterThan(0);
    fireEvent.click(screen.getByRole("button", { name: "Надіслати" }));
    expect((await screen.findByRole("alert")).textContent).toMatch(/має бути до півночі/);
    expect(create).not.toHaveBeenCalled();
  });

  it("does not call a car free when the schedule could not be read", async () => {
    vi.spyOn(transportApi, "orders").mockResolvedValue([]);
    vi.spyOn(transportApi, "schedule").mockRejectedValue(new Error("offline"));
    renderPage(base);
    fireEvent.click(await screen.findByRole("button", { name: /Нове замовлення/ }));
    await screen.findByLabelText("Прізвище та ініціали померлого");
    pickCar("Автомобіль", "АА 1111 АА");
    expect(await screen.findByText("Не вдалося перевірити зайнятість")).toBeDefined();
    expect(screen.queryByText("Того дня авто вільне")).toBeNull();
  });

  it("warns about a next-day booking that a late delivery runs into", async () => {
    const today = todayIso();
    const tomorrow = shiftDay(today, 1);
    vi.spyOn(transportApi, "orders").mockResolvedValue([]);
    vi.spyOn(transportApi, "schedule").mockResolvedValue({
      ...emptySchedule(),
      bookings: [{ resource: "car:1", start: `${tomorrow}T00:30`, end: `${tomorrow}T02:30`, part: "route", source: "order", id: 9, status: "accepted", military: false, mine: false, organisation: "", title: "", holds: true }],
    });
    renderPage(base);
    fireEvent.click(await screen.findByRole("button", { name: /Нове замовлення/ }));
    await screen.findByLabelText("Прізвище та ініціали померлого");
    pickCar("Автомобіль", "АА 1111 АА");
    fireEvent.change(screen.getByLabelText("Час доставки"), { target: { value: "2300" } });
    expect(await screen.findByText("Обраний час перетинається із зайнятим.")).toBeDefined();
    expect(transportApi.schedule).toHaveBeenCalledWith({ from: today, days: 2 });
  });

  it("refuses a carrying in the same car before the delivery", async () => {
    vi.spyOn(transportApi, "orders").mockResolvedValue([]);
    const create = vi.spyOn(transportApi, "create").mockResolvedValue(order({}));
    renderPage(base);
    fireEvent.click(await screen.findByRole("button", { name: /Нове замовлення/ }));
    await screen.findByLabelText("Прізвище та ініціали померлого");
    pickCar("Автомобіль", "АА 1111 АА");
    fillDelivery();
    fireEvent.click(screen.getAllByRole("switch", { name: "Винос" })[0]);
    fireEvent.change(screen.getByLabelText("Час виносу (час авто)"), { target: { value: "0800" } });
    pickCemetery();
    fireEvent.click(screen.getByRole("button", { name: "Надіслати" }));
    expect((await screen.findByRole("alert")).textContent).toMatch(/не може бути раніше доставки \(09:30\)/);
    expect(create).not.toHaveBeenCalled();
  });

  it("says when the chosen car and hall are already busy that day, leaving out the order being edited", async () => {
    const today = todayIso();
    const busy = (resource: string, id: number, start: string, end: string, part: Schedule["bookings"][number]["part"] = "route") => ({
      resource, start: `${today}T${start}`, end: `${today}T${end}`, part, source: "order" as const, id, status: "accepted", military: false, mine: false, organisation: "", title: "", holds: true,
    });
    vi.spyOn(transportApi, "schedule").mockResolvedValue({
      ...emptySchedule(),
      bookings: [busy("car:1", 9, "12:00", "14:00"), busy("car:1", 1, "09:30", "11:30"), busy("place:4", 9, "15:00", "16:00", "ritual")],
    });
    vi.spyOn(transportApi, "orders").mockResolvedValue([order({ id: 1, delivery: { car_number: "АА 1111 АА", car_id: 1, departure: "Дім", time: "09:30", destination: "Морг", stops: [] } })]);
    renderPage(base);
    const card = await screen.findByRole("article", { name: /Іваненко/ });
    fireEvent.click(within(card).getByRole("button", { name: /Редагувати|Змінити/ }));
    expect(await screen.findByText("Того дня авто зайняте:")).toBeDefined();
    expect(screen.getByText("12:00–14:00")).toBeDefined(); // its own 09:30 block is not counted
    fireEvent.change(screen.getByLabelText("Час доставки"), { target: { value: "1300" } });
    expect(screen.getByText("Обраний час перетинається із зайнятим.")).toBeDefined();
    fireEvent.click(screen.getByRole("switch", { name: "Прощання" }));
    fireEvent.change(screen.getByLabelText("Де прощання"), { target: { value: "4" } });
    expect(screen.getByText("Того дня зал зайнятий:")).toBeDefined();
    expect(transportApi.schedule).toHaveBeenCalledWith({ from: today, days: 1 });
  });

  it("shows the car once on a card and flags an order that has none", async () => {
    vi.spyOn(transportApi, "orders").mockResolvedValue([
      order({
        id: 1,
        deceased: "Одне авто",
        same_car: true,
        delivery: { car_number: "АА 1111 АА", departure: "Дім", time: "09:00", destination: "Морг", stops: [] },
        carriers: { car_number: "АА 1111 АА", departure: "Морг", count: 4, time: "11:00", cemetery_number: "3", stops: ["Церква"], bearers: [], final: null, time_from_ritual: false },
        car_bookings: [{ car_number: "АА 1111 АА", car_id: 1, start: `${todayIso()}T09:00`, end: `${todayIso()}T13:00`, part: "route" }],
        sort_time: "09:00",
      }),
      order({ id: 2, deceased: "Без авто", delivery: { car_number: "", departure: "Дім", time: "12:00", destination: "Морг", stops: [] }, sort_time: "12:00" }),
    ]);
    renderPage(dispatcher);
    const one = await screen.findByRole("article", { name: /Одне авто/ });
    expect(within(one).getAllByText("АА 1111 АА")).toHaveLength(1);
    expect(within(one).getByText("Одне авто на доставку й винос")).toBeDefined();
    // The carrying leg continues from the delivery's end point: it is not repeated as another "from".
    expect(within(within(one).getByRole("region", { name: "Винос" })).queryByText(/Морг/)).toBeNull();
    // An old row names its cemetery by number; the car's one block is shown.
    expect(within(one).getByText("Кладовище № 3")).toBeDefined();
    expect(within(one).getByText("Авто зайняте 09:00–13:00")).toBeDefined();
    const none = screen.getByRole("article", { name: /Без авто/ });
    expect(within(none).getByText("Авто не призначено")).toBeDefined();
  });

  it("marks today's orders urgent and keeps an order for next week in work", async () => {
    const today = todayIso();
    const week = shiftDay(today, 7);
    vi.spyOn(transportApi, "orders").mockResolvedValue([
      order({ id: 1, deceased: "Сьогоднішній" }),
      order({ id: 2, deceased: "Вже виконаний", status: "done", can_edit: false }),
    ]);
    vi.spyOn(transportApi, "days").mockResolvedValue([
      { date: today, total: 1, open: 1, attention: 0, military_open: 0, by_status: { submitted: 1 } },
      { date: week, total: 1, open: 1, attention: 0, military_open: 0, by_status: { accepted: 1 } },
    ]);
    renderPage(base);
    const card = await screen.findByRole("article", { name: /Сьогоднішній/ });
    expect(within(card).getByText("Терміново · сьогодні")).toBeDefined();
    // A closed order of today names its day without urgency.
    const done = screen.getByRole("article", { name: /Вже виконаний/ });
    expect(within(done).queryByText(/Терміново/)).toBeNull();
    expect(within(done).getByText("Сьогодні")).toBeDefined();
    // The order a week ahead is listed under "ahead" and opens its day.
    const ahead = await screen.findByRole("button", { name: /через 7 днів/ });
    fireEvent.click(ahead);
    await waitFor(() => expect(transportApi.orders).toHaveBeenLastCalledWith({ date: week }));
  });

  it("warns about orders of past days that were never closed and jumps there", async () => {
    const today = todayIso();
    const old = shiftDay(today, -3);
    vi.spyOn(transportApi, "orders").mockResolvedValue([]);
    vi.spyOn(transportApi, "days").mockResolvedValue([{ date: old, total: 2, open: 2, attention: 1, military_open: 0, by_status: { submitted: 1, accepted: 1 } }]);
    renderPage(dispatcher);
    expect((await screen.findByText(/Незакриті заявки за минулі дні: 2/)).textContent).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: /Показати/ }));
    await waitFor(() => expect(transportApi.orders).toHaveBeenLastCalledWith({ date: old }));
  });

  it("shows on the day strip how many orders are in work and which wait for an answer", async () => {
    const today = todayIso();
    const tomorrow = shiftDay(today, 1);
    vi.spyOn(transportApi, "orders").mockResolvedValue([]);
    vi.spyOn(transportApi, "days").mockResolvedValue([{ date: tomorrow, total: 3, open: 2, attention: 1, military_open: 1, by_status: { submitted: 1, accepted: 1, done: 1 } }]);
    renderPage(dispatcher);
    const strip = await screen.findByRole("list", { name: "Дні із заявками" });
    const cell = await within(strip).findByRole("button", { name: /у роботі 2 із 3, чекають відповіді 1, військових 1/ });
    fireEvent.click(cell);
    await waitFor(() => expect(transportApi.orders).toHaveBeenLastCalledWith({ date: tomorrow }));
    expect(cell.getAttribute("aria-pressed")).toBe("true");
  });

  it("opens the day of an order saved for another day, so it does not vanish", async () => {
    const after = shiftDay(todayIso(), 2);
    vi.spyOn(transportApi, "orders").mockResolvedValue([]);
    vi.spyOn(transportApi, "create").mockResolvedValue(order({ service_date: after }));
    renderPage(base);
    fireEvent.click(await screen.findByRole("button", { name: /Нове замовлення/ }));
    fireEvent.click(await screen.findByRole("button", { name: "Післязавтра" }));
    pickCar("Автомобіль", "АА 1111 АА");
    fillDelivery();
    fireEvent.click(screen.getByRole("button", { name: "Надіслати" }));
    await waitFor(() => expect(transportApi.create).toHaveBeenCalledWith(expect.objectContaining({ service_date: after })));
    expect(await screen.findByText(/Замовлення надіслано на/)).toBeDefined();
    await waitFor(() => expect(transportApi.orders).toHaveBeenLastCalledWith({ date: after }));
  });

  it("shows the overdue banner to the dispatcher only, not to a desk", async () => {
    const old = shiftDay(todayIso(), -3);
    const week = shiftDay(todayIso(), 7);
    vi.spyOn(transportApi, "orders").mockResolvedValue([]);
    // One query feeds both the banner and «Попереду в роботі»: once the chip is there, the banner would be too.
    vi.spyOn(transportApi, "days").mockResolvedValue([
      { date: old, total: 2, open: 2, attention: 0, military_open: 0, by_status: { accepted: 2 } },
      { date: week, total: 1, open: 1, attention: 0, military_open: 0, by_status: { accepted: 1 } },
    ]);
    renderPage(base);
    await screen.findByRole("button", { name: /через 7 днів/ });
    expect(screen.queryByText(/Незакриті заявки/)).toBeNull();
  });

  it("marks a military order apart from urgent and filters military orders", async () => {
    vi.spyOn(transportApi, "orders").mockResolvedValue([
      order({ id: 1, deceased: "Військовий", military: true }),
      order({ id: 2, deceased: "Звичайний" }),
    ]);
    renderPage(dispatcher);
    const mil = await screen.findByRole("article", { name: /Військовий/ });
    expect(within(mil).getByText("Військове")).toBeDefined();
    expect(within(mil).getByText("Терміново · сьогодні")).toBeDefined();
    expect(within(screen.getByRole("article", { name: /Звичайний/ })).queryByText("Військове")).toBeNull();
    fireEvent.change(screen.getByLabelText("Статус"), { target: { value: "military" } });
    await waitFor(() => expect(screen.queryByRole("article", { name: /Звичайний/ })).toBeNull());
    expect(screen.getByRole("article", { name: /Військовий/ })).toBeDefined();
  });

  it("an override holder corrects any order with a reason and sees the conflicts it left", async () => {
    const corrector: SessionDTO = { ...dispatcher, permissions: ["transport.orders.manage", "transport.orders.override"] };
    const done = order({
      status: "done",
      can_edit: false,
      can_override: true,
      delivery: { car_number: "АА 1111 АА", car_id: 1, departure: "Дім", time: "09:00", destination: "Зал «Світлиця»", stops: [] },
      ritual: { place_id: 4, place: "Зал «Світлиця»", place_kind: "mourning_house", time: "10:00", end: "11:00", minutes: 60 },
      carriers: { car_number: "АА 1111 АА", car_id: 1, departure: "Зал «Світлиця»", count: 4, time: "11:00", cemetery_number: "", stops: [], bearers: ["Петренко О."], final, time_from_ritual: true },
      same_car: true,
    });
    vi.spyOn(transportApi, "orders").mockResolvedValue([done, order({ id: 2, deceased: "Інший" })]);
    const override = vi.spyOn(transportApi, "override").mockResolvedValue({ order: done, warnings: ["Авто АА 1111 АА уже зайняте: 12:00–14:00. Оберіть інший час або авто."] });
    renderPage(corrector);
    const card = await screen.findByRole("article", { name: /Іваненко/ });
    expect(within(card).getByText(/Прощання: Зал «Світлиця»/)).toBeDefined();
    // Only orders that say so can be corrected.
    expect(within(screen.getByRole("article", { name: /Інший/ })).queryByRole("button", { name: "Змінити вручну" })).toBeNull();
    fireEvent.click(within(card).getByRole("button", { name: "Змінити вручну" }));
    const dialog = await screen.findByRole("dialog", { name: "Ручне коригування" });
    expect(await within(dialog).findByText(/Перевірки зайнятості й порядку часу не застосовуються/)).toBeDefined();
    // The carrying time that only followed the ritual stays empty, so it keeps following it.
    expect((within(dialog).getByLabelText("Час виносу (час авто)") as HTMLInputElement).value).toBe("");
    fireEvent.change(within(dialog).getByLabelText("Статус"), { target: { value: "accepted" } });
    fireEvent.change(within(dialog).getByLabelText("Тривалість прощання, хв"), { target: { value: "90" } });
    // The form shows where the longer ritual puts the carrying (the server computes it the same way).
    expect(within(dialog).getByText(/Винос о 11:30/)).toBeDefined();
    fireEvent.click(within(dialog).getByRole("button", { name: "Зберегти коригування" }));
    expect((await within(dialog).findByRole("alert")).textContent).toMatch(/причину зміни/);
    expect(override).not.toHaveBeenCalled();
    fireEvent.change(within(dialog).getByLabelText("Причина зміни"), { target: { value: "Родина перенесла прощання" } });
    fireEvent.click(within(dialog).getByRole("button", { name: "Зберегти коригування" }));
    await waitFor(() => expect(override).toHaveBeenCalledTimes(1));
    const [id, input] = override.mock.calls[0];
    expect(id).toBe(1);
    expect(input).toMatchObject({ status: "accepted", ritual_minutes: 90, trip_minutes: 120, reason: "Родина перенесла прощання", ritual: { place_id: 4, time: "10:00" }, carriers: { time: "" } });
    expect(input).not.toHaveProperty("bearers"); // unchanged bearers are kept
    expect((await screen.findByText(/Збережено, але є накладки: Авто АА 1111 АА уже зайняте/)).textContent).toBeTruthy();
  });
});
