import cascadeLayers from "@csstools/postcss-cascade-layers";
import { transform } from "lightningcss";
import postcss, { type Declaration, type Root } from "postcss";
import type { Plugin } from "vite";

/** What the second stylesheet is written for. The JavaScript build (vite.config.ts) and `.old-browser` (index.css) name the same floor. */
const LEGACY = { chrome: 88 << 16, safari: (14 << 16) | (1 << 8), ios_saf: (14 << 16) | (5 << 8) };

/** Tailwind moves, turns and scales with separate properties (Chrome 104); before them there was only `transform`. */
const AS_TRANSFORM: Record<string, (value: string) => string> = {
  translate: (v) => {
    const parts = postcss.list.space(v);
    return `translate(${parts.join(",")})`;
  },
  rotate: (v) => `rotate(${v})`,
  scale: (v) => `scale(${postcss.list.space(v).join(",")})`,
};

function plainTransforms(decl: Declaration) {
  const write = AS_TRANSFORM[decl.prop];
  if (!write || decl.value === "none") return;
  decl.value = write(decl.value);
  decl.prop = "transform";
}

const MIX = /color-mix\(in \w+,\s*var\(--([\w-]+)\)\s+([\d.]+)%,\s*(?:transparent|#0000)\)/g;
const channels = (hex: string) => {
  const digits = hex.slice(1);
  const full = digits.length === 3 ? digits.replace(/./g, "$&$&") : digits;
  return [0, 2, 4].map((i) => parseInt(full.slice(i, i + 2), 16)).join(",");
};

/**
 * `bg-destructive/10` is a color-mix of a theme variable, with the solid colour for browsers without it: red text on red.
 * Every theme colour gets its channels in `--<name>-rgb` instead, and the mix becomes an rgba() of them.
 */
function plainMixes(root: Root) {
  root.walkAtRules("supports", (rule) => {
    if (rule.params.replace(/\s/g, "").startsWith("(color:color-mix(") && rule.nodes) rule.replaceWith(rule.nodes);
  });
  root.walkDecls((decl) => {
    if (/^--[\w-]+$/.test(decl.prop) && /^#([\da-f]{3}|[\da-f]{6})$/i.test(decl.value)) {
      decl.after({ prop: `${decl.prop}-rgb`, value: channels(decl.value) });
    }
    decl.value = decl.value.replace(MIX, (_all, name: string, percent: string) => `rgba(var(--${name}-rgb),${Number(percent) / 100})`);
    // What is still a mix (of currentcolor) keeps the solid colour written before it.
    if (decl.value.includes("color-mix(")) decl.remove();
  });
}

/** The app's stylesheet without cascade layers, color-mix, range media queries and separate transforms. */
export async function toLegacyCss(css: string): Promise<string> {
  const flat = await postcss([{ postcssPlugin: "plain-mixes", Once: plainMixes }, cascadeLayers(), { postcssPlugin: "plain-transforms", Declaration: plainTransforms }]).process(css, { from: undefined });
  return transform({ filename: "legacy.css", code: Buffer.from(flat.css), minify: true, targets: LEGACY }).code.toString();
}

/** Writes `<name>.legacy.css` beside every stylesheet of the build; `platform/device/legacyCss.ts` loads it where layers are unknown. */
export function legacyCss(): Plugin {
  return {
    name: "legacy-css",
    apply: "build",
    enforce: "post",
    generateBundle: {
      order: "post",
      async handler(_options, bundle) {
        for (const file of Object.values(bundle)) {
          if (file.type !== "asset" || !file.fileName.endsWith(".css")) continue;
          const source = typeof file.source === "string" ? file.source : Buffer.from(file.source).toString("utf8");
          this.emitFile({ type: "asset", fileName: file.fileName.replace(/\.css$/, ".legacy.css"), source: await toLegacyCss(source) });
        }
      },
    },
  };
}
