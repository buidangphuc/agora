import { reasonText, refusalText } from "@fe-platform/contract/views/refusals";

export type Answer<S extends string> = S | { status: S; words: string };

export const wordsOf = (err: unknown) => refusalText(err, "admin");

export const wordsFor = (key: string) => reasonText(key, "admin");

export function answer<S extends string>(status: S, err: unknown): Answer<S> {
  const words = wordsOf(err);
  return words ? { status, words } : status;
}

export function read<S extends string>(
  value: Answer<S>,
): { status: S; words?: string } {
  return typeof value === "string" ? { status: value } : value;
}
