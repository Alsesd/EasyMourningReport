import { captureInstallPrompt } from "@/platform/device/installPrompt";
import { PageLoadGuard, watchPageLoads } from "@/platform/device/PageLoadGuard";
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
listenToWorker();
watchPageLoads();

const rootElement = document.getElementById("root");
if (rootElement) {
  ReactDOM.createRoot(rootElement).render(
    <React.StrictMode>
      <PageLoadGuard>
        <App />
      </PageLoadGuard>
    </React.StrictMode>
  );
}

captureInstallPrompt();

if ("serviceWorker" in navigator && !import.meta.env.DEV) {
  window.addEventListener("load", () => {
    startWorker(files).catch(() => {});
  });
}
