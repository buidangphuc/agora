export const FORBIDDEN_WORDS = [
  "eval",
  "judge",
  "guard",
  "synthetic",
  "arm",
  "model",
  "gold",
  "control",
] as const;

export function forbiddenMatches(
  text: string,
  words: readonly string[] = FORBIDDEN_WORDS,
): string[] {
  const found: string[] = [];
  for (const w of words) {
    const re = new RegExp(`(?<![\\p{L}\\p{N}_])${w}(?![\\p{L}\\p{N}_])`, "giu");
    for (const m of text.matchAll(re)) found.push(m[0]);
  }
  return found;
}
