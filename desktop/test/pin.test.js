"use strict";
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const { test } = require("node:test");
const { external, inApp, signedByCA, verdict } = require("../pin");

const read = (f) => fs.readFileSync(path.join(__dirname, f), "utf8");
const ca = read("ca.pem");
const other = read("other.pem");
const leaf = read("leaf.pem");

test("accept a certificate of the daemon only from the jad CA", () => {
  assert.equal(verdict("127.0.0.1", leaf, ca), 0);
  assert.equal(verdict("localhost", leaf, ca), 0);
  assert.equal(verdict("127.0.0.1", leaf, other), -2);
  assert.equal(verdict("127.0.0.1", other, ca), -2);
  assert.equal(verdict("127.0.0.1", "garbage", ca), -2);
});

test("leave other hosts to Chromium", () => {
  assert.equal(verdict("example.com", leaf, ca), -3);
});

test("refuse an expired certificate", () => {
  assert.equal(signedByCA(leaf, ca, new Date("1990-01-01")), false);
});

test("keep the web interface in the app and open other links outside", () => {
  const ui = "https://127.0.0.1:7433";
  assert.equal(inApp("https://127.0.0.1:7433/#detach=a/1", ui), true);
  assert.equal(inApp("https://127.0.0.1:7434/x", ui), false);
  assert.equal(inApp("not a url", ui), false);
  assert.equal(external("https://example.com/"), true);
  assert.equal(external("file:///etc/passwd"), false);
  assert.equal(external("javascript:alert(1)"), false);
});

test("leave a certificate of the administrator to the system trust store", () => {
  assert.equal(verdict("localhost", leaf, ""), -3);
});
