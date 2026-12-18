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

/**
 * Returns the items with a match, the best first, at most limit. bonus
 * adds to the score of a match, for example for a git repo.
 */
export function rank<T>(
  query: string,
  items: T[],
  key: (t: T) => string,
  limit: number,
  bonus?: (t: T) => number,
): T[] {
  const out: { item: T; s: number }[] = [];
  for (const item of items) {
    const s = score(query, key(item));
    if (s !== null) {
      out.push({ item, s: s + (bonus?.(item) ?? 0) });
    }
  }
  out.sort((a, b) => b.s - a.s);
  return out.slice(0, limit).map((x) => x.item);
}

/**
 * Returns the indexes in text of the characters that score matched, for a
 * highlight. The match is the same first match in order as in score.
 */
export function positions(query: string, text: string): number[] {
  const q = query.toLowerCase().replace(/\s+/g, "");
  const t = text.toLowerCase();
  const out: number[] = [];
  let ti = 0;
  for (const c of q) {
    const i = t.indexOf(c, ti);
    if (i < 0) {
      return [];
    }
    out.push(i);
    ti = i + 1;
  }
  return out;
}

/** One part of a text with a highlight, as marks gives it. */
export interface Mark {
  text: string;
  hit: boolean;
}

/** Splits text into parts with and without a match, from positions. */
export function marks(text: string, hits: number[]): Mark[] {
  const set = new Set(hits);
  const out: Mark[] = [];
  for (let i = 0; i < text.length; i++) {
    const hit = set.has(i);
    const last = out[out.length - 1];
    if (last && last.hit === hit) {
      last.text += text[i];
    } else {
      out.push({ text: text[i] ?? "", hit });
    }
  }
  return out;
}
