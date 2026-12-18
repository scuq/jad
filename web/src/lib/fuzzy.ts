/**
 * Scores text for a query of characters in order, as quick open matches.
 * Returns null if the text does not hold all characters of the query in
 * order. A higher score is a better match: characters in a row, a
 * character after "/", "-", "_", "." or at the start, and a match in the
 * last path segment count more. Case is ignored.
 */
export function score(query: string, text: string): number | null {
  const q = query.toLowerCase().replace(/\s+/g, "");
  if (q === "") {
    return 0;
  }
  const t = text.toLowerCase();
  const baseStart = text.lastIndexOf("/") + 1;
  let s = 0;
  let ti = 0;
  let prev = -2;
  for (const c of q) {
    const i = t.indexOf(c, ti);
    if (i < 0) {
      return null;
    }
    s += 1;
    if (i === prev + 1) {
      s += 3;
    }
    if (i === 0 || "/-_. ".includes(t[i - 1] ?? "")) {
      s += 2;
    }
    if (i >= baseStart) {
      s += 1;
    }
    prev = i;
    ti = i + 1;
  }
  // A shorter text with the same match is the better one.
  return s - text.length / 1000;
}

/** Returns the items with a match, the best first, at most limit. */
export function rank<T>(query: string, items: T[], key: (t: T) => string, limit: number): T[] {
  const out: { item: T; s: number }[] = [];
  for (const item of items) {
    const s = score(query, key(item));
    if (s !== null) {
      out.push({ item, s });
    }
  }
  out.sort((a, b) => b.s - a.s);
  return out.slice(0, limit).map((x) => x.item);
}
