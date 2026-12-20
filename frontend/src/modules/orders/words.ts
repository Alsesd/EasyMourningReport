/**
 * A sum in Ukrainian words for the contract («Вартість послуг становить … (сума словами)»):
 * 1245000 cents -> "дванадцять тисяч чотириста п’ятдесят гривень 00 копійок".
 */

const ONES_M = ["", "один", "два", "три", "чотири", "п’ять", "шість", "сім", "вісім", "дев’ять"];
const ONES_F = ["", "одна", "дві", "три", "чотири", "п’ять", "шість", "сім", "вісім", "дев’ять"];
const TEENS = ["десять", "одинадцять", "дванадцять", "тринадцять", "чотирнадцять", "п’ятнадцять", "шістнадцять", "сімнадцять", "вісімнадцять", "дев’ятнадцять"];
const TENS = ["", "", "двадцять", "тридцять", "сорок", "п’ятдесят", "шістдесят", "сімдесят", "вісімдесят", "дев’яносто"];
const HUNDREDS = ["", "сто", "двісті", "триста", "чотириста", "п’ятсот", "шістсот", "сімсот", "вісімсот", "дев’ятсот"];

/** The form of a noun after n: [1 гривня, 2–4 гривні, 5+ гривень]. */
export function plural(n: number, forms: [string, string, string]): string {
  const m10 = n % 10;
  const m100 = n % 100;
  if (m10 === 1 && m100 !== 11) return forms[0];
  if (m10 >= 2 && m10 <= 4 && (m100 < 12 || m100 > 14)) return forms[1];
  return forms[2];
}

function triple(n: number, feminine: boolean): string[] {
  const out: string[] = [];
  const h = Math.floor(n / 100);
  const rest = n % 100;
  if (h) out.push(HUNDREDS[h]);
  if (rest >= 10 && rest < 20) out.push(TEENS[rest - 10]);
  else {
    if (Math.floor(rest / 10)) out.push(TENS[Math.floor(rest / 10)]);
    if (rest % 10) out.push((feminine ? ONES_F : ONES_M)[rest % 10]);
  }
  return out;
}

const SCALES: { forms: [string, string, string]; feminine: boolean }[] = [
  { forms: ["", "", ""], feminine: true }, // hryvnias are feminine: «одна гривня, дві гривні»
  { forms: ["тисяча", "тисячі", "тисяч"], feminine: true },
  { forms: ["мільйон", "мільйони", "мільйонів"], feminine: false },
  { forms: ["мільярд", "мільярди", "мільярдів"], feminine: false },
];

/** A whole number in words, the units in the feminine (for hryvnias). */
export function numberWords(n: number): string {
  if (n === 0) return "нуль";
  const parts: string[] = [];
  let scale = 0;
  let rest = Math.floor(n);
  while (rest > 0 && scale < SCALES.length) {
    const chunk = rest % 1000;
    if (chunk) {
      const words = triple(chunk, SCALES[scale].feminine);
      if (scale > 0) words.push(plural(chunk, SCALES[scale].forms));
      parts.unshift(words.join(" "));
    }
    rest = Math.floor(rest / 1000);
    scale++;
  }
  return parts.join(" ");
}

export function amountInWords(cents: number): string {
  const total = Math.max(0, Math.round(cents));
  const uah = Math.floor(total / 100);
  const kop = total % 100;
  return `${numberWords(uah)} ${plural(uah, ["гривня", "гривні", "гривень"])} ${String(kop).padStart(2, "0")} ${plural(kop, ["копійка", "копійки", "копійок"])}`;
}
