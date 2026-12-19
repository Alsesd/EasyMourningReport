import { describe, it, expect } from "vitest";
import { readdirSync, readFileSync, statSync } from "node:fs";
import { dirname, join, relative, resolve } from "node:path";

// Slice rules (CLAUDE.md): platform/ and ui/ never import modules/ or app/; a module never imports another module
// and never imports app/. Modules reach the shell only through platform/ and ui/.

function sources(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    const p = join(dir, name);
    if (statSync(p).isDirectory()) return sources(p);
    return /\.(ts|tsx)$/.test(name) && !/\.test\.tsx?$/.test(name) ? [p] : [];
  });
}

const importsIn = (file: string): string[] =>
  [...readFileSync(file, "utf8").matchAll(/(?:from|import)\s*\(?\s*["']([^"']+)["']/g)].map((m) => m[1]);

// Where an import points inside src/, as "modules/reports/x" or "app/y"; null for packages.
// Resolves both the "@/" alias and relative paths, so "../modules/x" cannot slip past the rules.
function target(file: string, spec: string): string | null {
  let abs: string;
  if (spec === "@" || spec.startsWith("@/")) abs = resolve("src", spec.slice(2));
  else if (spec.startsWith(".")) abs = resolve(dirname(file), spec);
  else return null;
  return relative(resolve("src"), abs).split("\\").join("/");
}
const under = (t: string | null, dir: string) => t !== null && (t === dir || t.startsWith(`${dir}/`));

describe("frontend slice boundaries", () => {
  it("platform/ and ui/ do not import modules/ or app/", () => {
    const bad = ["src/platform", "src/ui"].flatMap((d) =>
      sources(d).flatMap((f) => importsIn(f).filter((i) => under(target(f, i), "modules") || under(target(f, i), "app")).map((i) => `${f} -> ${i}`)),
    );
    expect(bad).toEqual([]);
  });

  it("a module imports neither another module nor app/", () => {
    const bad = readdirSync("src/modules")
      .filter((m) => statSync(join("src/modules", m)).isDirectory())
      .flatMap((m) =>
        sources(join("src/modules", m)).flatMap((f) =>
          importsIn(f)
            .filter((i) => {
              const t = target(f, i);
              return under(t, "app") || (under(t, "modules") && !under(t, `modules/${m}`));
            })
            .map((i) => `${f} -> ${i}`),
        ),
      );
    expect(bad).toEqual([]);
  });
});
