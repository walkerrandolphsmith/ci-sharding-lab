export type Doc = { id: string; text: string };

export function buildIndex(docs: Doc[]): Map<string, Set<string>> {
  const index = new Map<string, Set<string>>();
  for (const doc of docs) {
    for (const word of doc.text.toLowerCase().split(/\W+/).filter(Boolean)) {
      if (!index.has(word)) index.set(word, new Set());
      index.get(word)!.add(doc.id);
    }
  }
  return index;
}

export function search(index: Map<string, Set<string>>, query: string): string[] {
  const words = query.toLowerCase().split(/\W+/).filter(Boolean);
  if (words.length === 0) return [];
  const sets = words.map((w) => index.get(w) ?? new Set<string>());
  return [...sets[0]].filter((id) => sets.every((s) => s.has(id))).sort();
}
