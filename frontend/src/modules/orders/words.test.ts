import { describe, expect, it } from "vitest";
import { amountInWords, numberWords } from "./words";

describe("sum in words", () => {
  it("writes hryvnias and kopecks with the right forms", () => {
    expect(amountInWords(1245000)).toBe("дванадцять тисяч чотириста п’ятдесят гривень 00 копійок");
    expect(amountInWords(100)).toBe("одна гривня 00 копійок");
    expect(amountInWords(222)).toBe("дві гривні 22 копійки");
    expect(amountInWords(1101)).toBe("одинадцять гривень 01 копійка");
    expect(amountInWords(0)).toBe("нуль гривень 00 копійок");
  });

  it("handles thousands and millions", () => {
    expect(numberWords(21000)).toBe("двадцять одна тисяча");
    expect(numberWords(2_004_313)).toBe("два мільйони чотири тисячі триста тринадцять");
    expect(numberWords(115)).toBe("сто п’ятнадцять");
  });
});
