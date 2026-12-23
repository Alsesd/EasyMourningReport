import { afterEach, expect, it, vi } from "vitest";
import { toLegacyCss } from "../../../legacyCss";
import { loadLegacyCss } from "./legacyCss";

afterEach(() => {
  vi.unstubAllGlobals();
  document.head.innerHTML = "";
});

const page = () => {
  document.head.innerHTML = '<link rel="stylesheet" href="/static/app/assets/index-abc.css">';
};

it("leaves a current browser alone", () => {
  vi.stubGlobal("CSS", { supports: () => true });
  page();
  expect(loadLegacyCss()).toBeNull();
  expect(document.querySelectorAll("link")).toHaveLength(1);
});

it("replaces the stylesheet in an old browser, and still starts the app when the copy fails", async () => {
  vi.stubGlobal("CSS", { supports: () => false });
  page();
  const ready = loadLegacyCss();
  const copy = document.querySelector<HTMLLinkElement>('link[href$="index-abc.legacy.css"]');
  copy?.dispatchEvent(new Event("load"));
  await ready;
  expect(document.querySelectorAll("link")).toHaveLength(1);

  page();
  const failed = loadLegacyCss();
  document.querySelector('link[href$=".legacy.css"]')?.dispatchEvent(new Event("error"));
  await failed;
  expect(document.querySelector('link[href$="index-abc.css"]')).not.toBeNull();
});

it("writes a stylesheet without layers, range queries and separate transforms, keeping what wins", async () => {
  const css = await toLegacyCss(
    "@layer base,utilities;@layer utilities{.p{padding:1px;translate:1px 2px}@media (width>=40rem){.q{rotate:90deg}}}@layer base{#a.p{padding:9px}}",
  );
  expect(css).not.toMatch(/@layer|width>=|translate:|rotate:/);
  expect(css).toContain("min-width:40rem");
  expect(css).toMatch(/transform:translate\(1px,\s?2px\)/);
  document.head.innerHTML = `<style>${css}</style>`;
  document.body.innerHTML = '<p id="a" class="p"></p>';
  expect(getComputedStyle(document.getElementById("a") as HTMLElement).paddingTop).toBe("1px");
});

it("keeps half-transparent theme colours half-transparent", async () => {
  const css = await toLegacyCss(
    ":root{--red:#b32f43}.a{background:var(--red)}@supports (color:color-mix(in lab, red, red)){.a{background:color-mix(in oklab, var(--red) 10%, transparent)}}",
  );
  expect(css).toContain("--red-rgb:179,47,67");
  expect(css).toMatch(/rgba\(var\(--red-rgb\),\s?0?\.1\)/);
  expect(css).not.toContain("color-mix");
});
