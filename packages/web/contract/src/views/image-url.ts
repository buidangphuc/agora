export function imageUrl(base: string, key: string): string {
  if (!key) return "";
  if (/^https?:\/\//.test(key)) return key;
  return `${base.replace(/\/$/, "")}/${key}`;
}
