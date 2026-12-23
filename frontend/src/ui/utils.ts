import { type ClassValue, clsx } from "clsx";
import { extendTailwindMerge } from "tailwind-merge";

/** Tailwind's own names plus the theme's (`@theme` in app/index.css): a later class then replaces an earlier one of its kind. */
const twMerge = extendTailwindMerge({
  extend: {
    theme: {
      spacing: ["touch"],
      radius: ["card", "control"],
      shadow: ["card", "card-hover", "overlay"],
      animate: ["fade-in", "fade-out", "slide-down", "slide-up", "scale-in", "scale-out"],
    },
  },
});

export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs));
}
