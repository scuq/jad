/**
 * Returns the items that the filter text matches. Each word of the text
 * must be in the text of the item, in any case. An item in keep stays in
 * the list with each filter: a repo that waits for an answer of the user
 * must not hide.
 */
export function filterItems<T>(
  items: T[],
  query: string,
  text: (item: T) => string,
  keep: (item: T) => boolean = () => false,
): T[] {
  const words = query.toLowerCase().split(/\s+/).filter(Boolean);
  if (words.length === 0) {
    return items;
  }
  return items.filter((it) => {
    if (keep(it)) {
      return true;
    }
    const t = text(it).toLowerCase();
    return words.every((w) => t.includes(w));
  });
}
