"use strict";
// The bridge between the web interface and the app. When the session ends,
// the page gets a new one-time login ticket from the app: a daemon on macOS
// has no password login.
const { contextBridge, ipcRenderer } = require("electron");

contextBridge.exposeInMainWorld("jadDesktop", {
  ticket: () => ipcRenderer.invoke("jad:ticket"),
  onLogin: (fn) => {
    ipcRenderer.on("jad:login", () => fn());
  },
});
