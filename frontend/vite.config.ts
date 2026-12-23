/// <reference types="vitest" />
import { readFileSync } from "node:fs";
import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import path from "node:path";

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
  plugins: [react()],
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
    // Vite 8 would raise this to browsers of 2023; staff phones are older, so keep what Vite 6 built for.
    target: ["es2020", "edge88", "firefox78", "chrome87", "safari14"],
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
