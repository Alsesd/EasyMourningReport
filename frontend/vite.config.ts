/// <reference types="vitest" />
import { readFileSync } from "node:fs";
import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";
import path from "node:path";
import { legacyCss } from "./legacyCss.ts";

// The Go binary serves the production bundle from /static/app/; the dev server serves the app at /
// and forwards only backend-owned paths. BACKEND_URL points the proxy at another backend port.
const backend = process.env.BACKEND_URL ?? "http://127.0.0.1:8000";
// Keep the Host header: the backend's same-origin guard compares it with the browser's Origin.
const toBackend = { target: backend, changeOrigin: false };

/** The installed version of a package (not the range in package.json), shown on the administrator's health page. */
const installed = (name: string): string => {
  try {
    return JSON.parse(readFileSync(path.resolve(import.meta.dirname, "node_modules", name, "package.json"), "utf8")).version as string;
  } catch {
    return "";
  }
};

export default defineConfig(({ command }) => ({
  plugins: [react(), tailwindcss(), legacyCss()],
  base: command === "build" ? "/static/app/" : "/",
  define: {
    __APP_STACK__: JSON.stringify({ react: installed("react"), vite: installed("vite"), tailwind: installed("tailwindcss") }),
  },
  resolve: {
    alias: {
      "@": path.resolve(import.meta.dirname, "./src"),
    },
  },
  build: {
    outDir: "../internal/assets/static/app",
    emptyOutDir: true,
    // The JavaScript runs from Chrome 88 and iOS 14.5; anything older gets the note in index.html. The stylesheet is for
    // what Tailwind 4 needs, and browsers between the two load the flattened copy that legacyCss() writes.
    target: ["chrome88", "edge88", "firefox128", "safari14.1"],
    cssTarget: ["chrome111", "edge111", "firefox128", "safari16.4"],
    rolldownOptions: {
      output: {
        codeSplitting: {
          groups: [{ name: "vendor", test: /node_modules[\\/](react|react-dom|scheduler|react-router|react-router-dom|@tanstack)[\\/]/ }],
        },
      },
    },
  },
  server: {
    port: 5173,
    proxy: {
      "/api": toBackend,
      "/healthz": toBackend,
      "/manifest.webmanifest": toBackend,
      // Icons and other backend static files, but not the app bundle (Vite serves that in dev).
      "^/static/(?!app/)": toBackend,
    },
  },
  test: {
    globals: true,
    environment: "jsdom",
    setupFiles: "./src/test/setup.ts",
    // The update tests follow the real 1.5 s polling through a restart (about 5 s): the default 5 s is too tight.
    testTimeout: 20000,
  },
}));
