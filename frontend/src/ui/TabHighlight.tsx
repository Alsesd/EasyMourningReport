import { useLayoutEffect, useRef } from "react";

/** Keep the highlight behind the labels, including when transport tabs wrap onto another row. */
export function TabHighlight({ active }: { active: string }) {
  const ref = useRef<HTMLSpanElement>(null);
  const previous = useRef(active);

  useLayoutEffect(() => {
    const marker = ref.current;
    const list = marker?.parentElement;
    const selected = list?.querySelector<HTMLElement>('[role="tab"][aria-selected="true"]');
    if (!marker || !list || !selected) return;

    const align = () => {
      Object.assign(marker.style, {
        width: selected.offsetWidth + "px",
        height: selected.offsetHeight + "px",
        transform: `translate(${selected.offsetLeft}px, ${selected.offsetTop}px)`,
      });
    };
    align();
    const observer = typeof ResizeObserver === "undefined" ? null : new ResizeObserver(align);
    observer?.observe(list);
    list.querySelectorAll('[role="tab"]').forEach((tab) => observer?.observe(tab));

    // Only a change of selection enters the panel. Leave focus and component state intact.
    const panel = document.getElementById(selected.getAttribute("aria-controls") ?? "");
    let entrance: Animation | undefined;
    if (previous.current !== active && panel?.animate && !window.matchMedia("(prefers-reduced-motion: reduce)").matches) {
      entrance = panel.animate(
        [{ opacity: 0.52, transform: "translateY(8px)" }, { opacity: 1, transform: "none" }],
        { duration: 230, easing: "cubic-bezier(.2,.8,.2,1)" },
      );
    }
    previous.current = active;
    return () => {
      observer?.disconnect();
      entrance?.cancel();
    };
  }, [active]);

  return <span ref={ref} aria-hidden="true" className="tab-highlight" />;
}
