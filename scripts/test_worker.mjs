// Exercise the shipped service worker with synthetic CacheStorage and an offline network.
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { runInNewContext } from "node:vm";
const origin = "https://fixture.invalid";
const path = "/static/app/assets/old-chunk.js";
const handlers = {};
const names = ["other-app", "legkyi-zvit-v25", "legkyi-zvit-v27-old", "legkyi-zvit-v28-new"];
const retained = new Set([path, "/offline", "/manifest.webmanifest"]);
const caches = {
  keys: async () => [...names],
  delete: async name => names.splice(names.indexOf(name), 1),
  open: async name => {
    assert.equal(name, "legkyi-zvit-v27-old");
    return {keys: async () => Array.from(retained, p => new Request(origin + p)),
      delete: async r => retained.delete(new URL(r.url).pathname)};
  },
  match: async request => typeof request === "string" ? request : retained.has(new URL(request.url).pathname) ? "saved chunk" : undefined,
};
const self = {LEGKYI_BUILD: {id: "new", files: []}, location: {origin}, clients: {claim() {}},
  addEventListener(type, fn) { handlers[type] = fn; }};
runInNewContext(readFileSync(new URL("../internal/assets/static/sw.js", import.meta.url), "utf8"),
  {URL, self, caches, fetch: async () => { throw Error("offline"); }});
let output;
handlers.activate({waitUntil(p) { output = p; }});
await output;
assert.deepEqual(names, ["other-app","legkyi-zvit-v27-old","legkyi-zvit-v28-new"]);
assert.deepEqual([...retained], [path]);
function get(route, mode) {
  let response;
  handlers.fetch({request:{url:origin + route,method:"GET",mode},respondWith(p){response=p;}});
  return response;
}
assert.equal(await get(path), "saved chunk");
assert.equal(await get("/orders", "navigate"), "/offline");
assert.equal(get("/api/v1/orders/1"), undefined);
console.log("Worker upgrade, previous chunk, offline navigation and API isolation passed");
