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
