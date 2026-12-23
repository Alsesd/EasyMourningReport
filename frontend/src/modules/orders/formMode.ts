/** Whether this device opens the order form short or full; the desk's last choice. */

const KEY = "legkyi.orders.short";

export function readShort(): boolean {
  try {
    return localStorage.getItem(KEY) === "1";
  } catch {
    return false;
  }
}

export function rememberShort(on: boolean): void {
  try {
    localStorage.setItem(KEY, on ? "1" : "0");
  } catch {
    // storage blocked: the full form is the default
  }
}
