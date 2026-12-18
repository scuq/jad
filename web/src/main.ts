import "./lib/legacy";
import { mount } from "svelte";
import App from "./App.svelte";
import "@fontsource-variable/inter";
import "@fontsource-variable/jetbrains-mono";
import "./app.css";

const target = document.getElementById("app");
if (!target) {
  throw new Error("index.html has no #app element");
}
// xterm.js measures the cell size at start: load the font first. A
// missing font gives the fallback, not an error.
await document.fonts.load('14px "JetBrains Mono Variable"').catch(() => undefined);
mount(App, { target });

// The service worker makes the page installable as an app. Without it the
// page works the same, so a refusal (for example an untrusted certificate)
// is not an error.
if ("serviceWorker" in navigator && import.meta.env.PROD) {
  navigator.serviceWorker.register("/sw.js", { scope: "/" }).catch(() => undefined);
}
