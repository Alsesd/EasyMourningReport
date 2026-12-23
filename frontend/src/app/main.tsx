import { captureInstallPrompt } from "@/platform/device/installPrompt";
import { PageLoadGuard, watchPageLoads } from "@/platform/device/PageLoadGuard";
import { loadLegacyCss } from "@/platform/device/legacyCss";
import { entryFiles, listenToWorker, startWorker } from "@/platform/device/worker";
import { applyUiScale, readUiScale } from "@/platform/theme/uiScale";
import React from "react";
import ReactDOM from "react-dom/client";
import { App } from "./App";
import "./index.css";

// The chosen interface scale before the first render, so the layout does not jump.
applyUiScale(readUiScale());

// Before the first render: the page's own files, and messages the service worker may already have sent.
const files = entryFiles();
// An old browser gets a stylesheet it understands (null in a current one). After entryFiles: the worker compares the
// page with the build by the names in index.html, and a swapped stylesheet would look like a new version.
const legacyStyles = loadLegacyCss();
listenToWorker();
watchPageLoads();

const rootElement = document.getElementById("root");
const render = () => {
  if (!rootElement) return;
  ReactDOM.createRoot(rootElement).render(
    <React.StrictMode>
      <PageLoadGuard>
        <App />
      </PageLoadGuard>
    </React.StrictMode>
  );
};
if (legacyStyles) void legacyStyles.then(render);
else render();

captureInstallPrompt();

if ("serviceWorker" in navigator && !import.meta.env.DEV) {
  window.addEventListener("load", () => {
    startWorker(files).catch(() => {});
  });
}
