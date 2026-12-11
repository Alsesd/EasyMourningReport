import { describe, it, expect, afterEach, vi } from "vitest";
import { api, ApiError } from "./client";
import { mockFetch } from "@/test/fetchMock";

describe("api client", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("sends JSON with the same-origin headers and builds the query string", async () => {
    const calls = mockFetch({ "GET /x": { ok: 1 }, "POST /x": { ok: 2 }, "PUT /x": { ok: 3 }, "PATCH /x": { ok: 4 }, "DELETE /x": { ok: 5 } });
    expect(await api.get("/x", { params: { a: 1, b: undefined, c: null, d: "z" } })).toEqual({ ok: 1 });
    expect(calls[0].url).toBe("/x?a=1&d=z");
    expect(await api.get("/x?q=1", { params: { a: 2 } })).toEqual({ ok: 1 });
    expect(calls[1].url).toBe("/x?q=1&a=2");
    expect(await api.post("/x", { n: 1 })).toEqual({ ok: 2 });
    expect(await api.put("/x", { n: 1 })).toEqual({ ok: 3 });
    expect(await api.patch("/x", { n: 1 })).toEqual({ ok: 4 });
    expect(await api.delete("/x")).toEqual({ ok: 5 });
    expect(calls[2].body).toEqual({ n: 1 });
    const fd = new FormData();
    await api.upload("/x", fd);
    expect(calls.at(-1)?.body).toBe(fd);
    const init = vi.mocked(globalThis.fetch).mock.calls[2][1] as RequestInit;
    expect((init.headers as Record<string, string>)["X-Requested-With"]).toBe("fetch");
  });

  it("turns every error shape into an ApiError with a readable message", async () => {
    mockFetch({
      "GET /detail": [409, { detail: "Конфлікт" }],
      "GET /message": [400, { message: "Повідомлення" }],
      "GET /errors": [422, { errors: [{ msg: "A" }, { msg: "" }, { msg: "B" }] }],
      "GET /empty-errors": [422, { errors: [] }],
      "GET /html": [500, "<html>"],
    });
    await expect(api.get("/detail")).rejects.toMatchObject({ status: 409, message: "Конфлікт" });
    await expect(api.get("/message")).rejects.toMatchObject({ message: "Повідомлення" });
    await expect(api.get("/errors")).rejects.toMatchObject({ message: "A; B" });
    await expect(api.get("/empty-errors")).rejects.toBeInstanceOf(ApiError);
    await expect(api.get("/html")).rejects.toMatchObject({ status: 500 });
  });

  it("returns null for 204 and survives a non-JSON error body", async () => {
    vi.stubGlobal("fetch", vi.fn(() => Promise.resolve({ ok: true, status: 204, json: () => Promise.reject(new Error("no body")) })));
    expect(await api.get("/none")).toBeNull();
    vi.stubGlobal("fetch", vi.fn(() => Promise.resolve({ ok: false, status: 502, statusText: "Bad Gateway", json: () => Promise.reject(new Error("not json")) })));
    await expect(api.get("/bad")).rejects.toMatchObject({ status: 502, message: "Сервер тимчасово недоступний. Спробуйте пізніше." });
    vi.stubGlobal("fetch", vi.fn(() => Promise.resolve({ ok: false, status: 500, statusText: "Internal Server Error", json: () => Promise.reject(new Error("not json")) })));
    await expect(api.get("/bad")).rejects.toMatchObject({ status: 500, message: "Помилка сервера (код 500)." });
  });

  it("turns a network failure into a Ukrainian ApiError with status 0", async () => {
    vi.stubGlobal("fetch", vi.fn(() => Promise.reject(new TypeError("Failed to fetch"))));
    const err = await api.get("/x").catch((e: unknown) => e);
    expect(err).toBeInstanceOf(ApiError);
    expect(err).toMatchObject({ status: 0, message: "Помилка зв’язку із сервером. Перевірте з’єднання." });
  });

  it("rethrows an abort unchanged", async () => {
    const abort = new DOMException("x", "AbortError");
    vi.stubGlobal("fetch", vi.fn(() => Promise.reject(abort)));
    await expect(api.get("/x")).rejects.toBe(abort);
  });

  it("never shows the browser's English status text", async () => {
    vi.stubGlobal("fetch", vi.fn(() => Promise.resolve(new Response("<html>bad gateway</html>", { status: 502, statusText: "Bad Gateway" }))));
    const err = (await api.get("/x").catch((e: unknown) => e)) as ApiError;
    expect(err.status).toBe(502);
    expect(err.message).not.toMatch(/HTTP|Bad Gateway/);
    vi.stubGlobal("fetch", vi.fn(() => Promise.resolve(new Response("<html>portal</html>", { status: 200 }))));
    await expect(api.get("/x")).rejects.toBeInstanceOf(ApiError);
  });
});
