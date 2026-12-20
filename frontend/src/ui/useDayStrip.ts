import { useLayoutEffect, useRef } from "react";

/** Keep the chosen day visible when the range or viewport changes, without scrolling the page. */
export function useDayStrip<T extends HTMLElement>(value: string, rangeStart: string) {
  const ref = useRef<T>(null);
  useLayoutEffect(() => {
    const strip = ref.current;
    const selected = strip?.querySelector<HTMLElement>('[aria-pressed="true"]');
    if (!strip || !selected) return;

    const centre = () => {
      const day = selected.getBoundingClientRect();
      strip.scrollLeft += day.left - strip.getBoundingClientRect().left + (day.width - strip.clientWidth) / 2;
    };
    centre();
    if (typeof ResizeObserver === "undefined") return;
    const observer = new ResizeObserver(centre);
    observer.observe(strip);
    return () => observer.disconnect();
  }, [value, rangeStart]);
  return ref;
}
