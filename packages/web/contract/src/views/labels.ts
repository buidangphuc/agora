import { en } from "./labels/en";
import type { LabelSet, Labels } from "./labels/types";
import { vi } from "./labels/vi";

export type Language = "vi" | "en";

export const DEFAULT_LANGUAGE: Language = "vi";

const TABLES: Record<Language, Labels> = { vi, en };

export function labelOf(
  set: LabelSet,
  code: string | undefined,
  language: Language = DEFAULT_LANGUAGE,
): string {
  const labels = TABLES[language];
  const table: Record<string, string> = labels[set];
  const key = code?.toUpperCase() ?? "";
  const text = Object.hasOwn(table, key) ? table[key] : table.UNSPECIFIED;
  return text || labels.unknown;
}
