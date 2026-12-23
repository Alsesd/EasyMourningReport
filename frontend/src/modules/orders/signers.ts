/**
 * The executor's signers typed on this device («Підписує від виконавця»), newest first, offered as suggestions so the
 * desk does not type the same name on every contract. Only names are kept, on this device only.
 */

const KEY = "legkyi.orders.signers";
const MAX = 5;

export function recentSigners(): string[] {
  try {
    const raw: unknown = JSON.parse(localStorage.getItem(KEY) ?? "[]");
    return Array.isArray(raw) ? raw.filter((x): x is string => typeof x === "string" && x.trim() !== "").slice(0, MAX) : [];
  } catch {
    return [];
  }
}

export function rememberSigner(name: string): void {
  const n = name.trim();
  if (!n) return;
  const list = [n, ...recentSigners().filter((x) => x !== n)].slice(0, MAX);
  try {
    localStorage.setItem(KEY, JSON.stringify(list));
  } catch {
    // storage full or disabled: suggestions are a convenience only
  }
}
