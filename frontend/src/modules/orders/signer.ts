/**
 * An employee's account name the way the contract signs it: «Т.П.Люлько». The same rule as the server's
 * (internal/orders/details.go signerInitials), used here only to preview the name before «Готово».
 */
export function signerInitials(name: string): string {
  const w = name.trim().split(/\s+/).filter(Boolean);
  if (name.includes(".")) return w.join(" ");
  const first = (s: string) => Array.from(s)[0]?.toUpperCase() ?? "";
  const initial = (s: string) => `${first(s)}.`;
  const surname = (s: string) => first(s) + Array.from(s).slice(1).join("");
  if (w.length === 2) return initial(w[0]) + surname(w[1]);
  if (w.length === 3) return initial(w[1]) + initial(w[2]) + surname(w[0]);
  return w.join(" ");
}
