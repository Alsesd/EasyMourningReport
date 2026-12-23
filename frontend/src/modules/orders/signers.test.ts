import { beforeEach, describe, expect, it } from "vitest";
import { recentSigners, rememberSigner } from "./signers";

describe("recent signers", () => {
  beforeEach(() => localStorage.clear());

  it("keeps the newest five, without repeats or blanks", () => {
    expect(recentSigners()).toEqual([]);
    for (const n of ["А", "Б", " ", "В", "Г", "Д", "Е", "Б"]) rememberSigner(n);
    expect(recentSigners()).toEqual(["Б", "Е", "Д", "Г", "В"]);
  });

  it("ignores a broken entry", () => {
    localStorage.setItem("legkyi.orders.signers", "{oops");
    expect(recentSigners()).toEqual([]);
  });
});
