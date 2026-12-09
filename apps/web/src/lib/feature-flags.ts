export type Flags = Record<string, { enabled: boolean; percent?: number }>;

function bucket(userId: string): number {
  let hash = 0;
  for (const ch of userId) hash = (hash * 31 + ch.charCodeAt(0)) >>> 0;
  return hash % 100;
}

export function isEnabled(flags: Flags, name: string, userId: string): boolean {
  const flag = flags[name];
  if (!flag || !flag.enabled) return false;
  if (flag.percent === undefined) return true;
  return bucket(userId) < flag.percent;
}
