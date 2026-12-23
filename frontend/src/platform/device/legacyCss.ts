/**
 * Browsers older than Chrome 99 / iOS 15.4 ignore cascade layers, and with them the whole Tailwind stylesheet; up to
 * Chrome 111 / iOS 16.4 they miss parts of it. They get the flattened copy the build writes beside it (frontend/legacyCss.ts).
 */
const HASHED_CSS = 'link[rel="stylesheet"][href*="/assets/"]';

function isCurrent(): boolean {
  return typeof CSS === "undefined" || !CSS.supports || CSS.supports("color", "color-mix(in lab, red, red)");
}

/** Resolves when the page has a stylesheet this browser understands; at once in a current browser. */
export function loadLegacyCss(): Promise<void> | null {
  if (isCurrent()) return null;
  const waiting = Array.from(document.querySelectorAll<HTMLLinkElement>(HASHED_CSS)).map(
    (link) =>
      new Promise<void>((resolve) => {
        const copy = document.createElement("link");
        copy.rel = "stylesheet";
        copy.href = (link.getAttribute("href") ?? "").replace(/\.css$/, ".legacy.css");
        // The flattened copy replaces the original, or the two would disagree where the browser knows layers.
        copy.onload = () => {
          link.remove();
          resolve();
        };
        copy.onerror = () => resolve();
        link.after(copy);
      }),
  );
  return Promise.all(waiting).then(() => undefined);
}
