"use strict";
// The desktop app of jad (ADR-018). It gets a one-time login URL and the
// local CA from "jad open --json", and shows the web interface of the
// daemon in a window.
const { app, BrowserWindow, dialog, ipcMain, session, shell } = require("electron");
const { execFile } = require("node:child_process");
const fs = require("node:fs");
const os = require("node:os");
const path = require("node:path");
const { external, inApp, verdict } = require("./pin");

app.setName("jad");
const icon = path.join(__dirname, "icon.png");
let win = null;

// jadBinary returns the jad command. An app that Finder or the menu
// starts has no ~/.local/bin on PATH.
function jadBinary() {
  if (process.env.JAD_BIN) return process.env.JAD_BIN;
  const local = path.join(os.homedir(), ".local", "bin", "jad");
  return fs.existsSync(local) ? local : "jad";
}

function openInfo() {
  return new Promise((resolve, reject) => {
    execFile(jadBinary(), ["open", "--json"], { timeout: 15000 }, (err, stdout, stderr) => {
      if (err) {
        reject(new Error(String(stderr || err.message).trim()));
        return;
      }
      try {
        resolve(JSON.parse(stdout));
      } catch (e) {
        reject(e);
      }
    });
  });
}

function guard(w, origin) {
  w.webContents.setWindowOpenHandler(({ url }) => {
    if (inApp(url, origin)) {
      return { action: "allow", overrideBrowserWindowOptions: { icon, autoHideMenuBar: true } };
    }
    if (external(url)) void shell.openExternal(url);
    return { action: "deny" };
  });
  w.webContents.on("will-navigate", (ev, url) => {
    if (inApp(url, origin)) return;
    ev.preventDefault();
    if (external(url)) void shell.openExternal(url);
  });
  w.webContents.on("did-create-window", (child) => guard(child, origin));
}

// waitInfo tries openInfo for up to 10 s: at login, the app can start
// before the daemon listens.
async function waitInfo() {
  for (let i = 0; ; i++) {
    try {
      return await openInfo();
    } catch (e) {
      if (i >= 9 || !/no daemon answers/.test(e.message)) throw e;
      await new Promise((r) => setTimeout(r, 1000));
    }
  }
}

// ticketOf returns the ticket of a login URL of "jad open --json".
function ticketOf(url) {
  const m = /^#ticket=([0-9a-f]{64})$/.exec(new URL(url).hash);
  if (!m) throw new Error("jad open gave no login ticket");
  return m[1];
}

// serveTickets gives a page of origin a new login ticket when its session
// ends. Only a frame of the web interface gets one.
function serveTickets(origin) {
  ipcMain.removeHandler("jad:ticket");
  ipcMain.handle("jad:ticket", async (ev) => {
    if (!ev.senderFrame || !inApp(ev.senderFrame.url, origin)) {
      throw new Error("only the web interface gets a ticket");
    }
    const info = await waitInfo();
    if (new URL(info.url).origin !== origin) {
      throw new Error("the address of the daemon changed: start the app again");
    }
    return ticketOf(info.url);
  });
}

async function start() {
  let info;
  try {
    info = await waitInfo();
  } catch (e) {
    dialog.showErrorBox(
      "jad",
      `The jad daemon does not answer.\n\n${e.message}`,
    );
    app.quit();
    return;
  }
  const ca = info.ca;
  session.defaultSession.setCertificateVerifyProc((req, cb) => {
    cb(verdict(req.hostname, req.certificate.data, ca));
  });
  const origin = new URL(info.url).origin;
  win = new BrowserWindow({
    width: 1400,
    height: 900,
    title: "jad",
    icon,
    autoHideMenuBar: true,
    backgroundColor: "#1b1b1b",
    webPreferences: {
      contextIsolation: true,
      sandbox: true,
      nodeIntegration: false,
      preload: path.join(__dirname, "preload.js"),
    },
  });
  serveTickets(origin);
  guard(win, origin);
  win.on("closed", () => {
    win = null;
  });
  await win.loadURL(info.url);
}

if (!app.requestSingleInstanceLock()) {
  app.quit();
} else {
  app.on("second-instance", () => {
    if (win) {
      if (win.isMinimized()) win.restore();
      win.focus();
      // "jad open" ran again: a page on the login form logs in again.
      win.webContents.send("jad:login");
    }
  });
  app.whenReady().then(start);
  app.on("activate", () => {
    if (!win) void start();
  });
  app.on("window-all-closed", () => app.quit());
}
