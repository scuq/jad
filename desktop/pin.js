"use strict";
// The trust rules of the app (ADR-018). They have no Electron import, so
// node --test runs them.
const { X509Certificate } = require("node:crypto");

// isLocal reports that a hostname is the loopback name of the daemon.
function isLocal(hostname) {
  return hostname === "127.0.0.1" || hostname === "localhost";
}

// signedByCA reports that the jad CA signed the PEM certificate leaf and
// that leaf is valid at now. It uses no system trust store.
function signedByCA(leafPem, caPem, now = new Date()) {
  try {
    const leaf = new X509Certificate(leafPem);
    const ca = new X509Certificate(caPem);
    if (!leaf.checkIssued(ca) || !leaf.verify(ca.publicKey)) return false;
    return new Date(leaf.validFrom) <= now && now <= new Date(leaf.validTo);
  } catch {
    return false;
  }
}

// verdict returns the result for setCertificateVerifyProc: 0 accepts, -2
// refuses, and -3 leaves the decision to Chromium. A certificate of the
// daemon must come from the jad CA.
// Without caPem, the gateway uses a certificate of the administrator,
// which the system trust store checks.
function verdict(hostname, leafPem, caPem, now = new Date()) {
  if (!isLocal(hostname) || !caPem) return -3;
  return signedByCA(leafPem, caPem, now) ? 0 : -2;
}

// inApp reports that a URL stays in the app: the origin of the web
// interface. The previews are frames of that page, not windows.
function inApp(url, uiOrigin) {
  try {
    return new URL(url).origin === uiOrigin;
  } catch {
    return false;
  }
}

// external reports that the default browser can open a URL.
function external(url) {
  try {
    const p = new URL(url).protocol;
    return p === "https:" || p === "http:";
  } catch {
    return false;
  }
}

module.exports = { isLocal, signedByCA, verdict, inApp, external };
