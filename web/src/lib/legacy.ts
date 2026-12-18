// The browser keys of aditor, the name of jad before ADR-012, move to the
// keys of jad. main.ts imports this module first, because other modules
// read localStorage when they load.

const OLD = "aditor.";
const NEW = "jad.";

/** Moves each key "aditor.X" to "jad.X", unless "jad.X" is set already. */
export function migrateStorage(s: Storage): void {
  const keys: string[] = [];
  for (let i = 0; i < s.length; i++) {
    const k = s.key(i);
    if (k?.startsWith(OLD)) keys.push(k);
  }
  for (const k of keys) {
    const v = s.getItem(k);
    const to = NEW + k.slice(OLD.length);
    if (v !== null && s.getItem(to) === null) s.setItem(to, v);
    s.removeItem(k);
  }
}

try {
  migrateStorage(localStorage);
} catch {
  // Without storage the view starts with its defaults.
}
