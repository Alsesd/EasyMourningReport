import { describe, expect, it } from "vitest";
import { signerInitials } from "./signer";

// The same examples as the server's TestSignerInitials.
describe("signer initials", () => {
  it("writes the contract's form", () => {
    expect(signerInitials("Люлько Тетяна Петрівна")).toBe("Т.П.Люлько");
    expect(signerInitials("Ірина Коваль")).toBe("І.Коваль");
    expect(signerInitials("  ірина   коваль ")).toBe("І.Коваль");
    expect(signerInitials("Т.П.Люлько")).toBe("Т.П.Люлько");
    expect(signerInitials("Люлько Т.П.")).toBe("Люлько Т.П.");
    expect(signerInitials("desk")).toBe("desk");
    expect(signerInitials("Олена-Марія Коваль-Бойко")).toBe("О.Коваль-Бойко");
    expect(signerInitials("")).toBe("");
    expect(signerInitials("А Б В Г")).toBe("А Б В Г");
  });
});
