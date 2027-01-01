import { formatDate, formatDateTime } from "../date-time";
import { fill } from "./fill";
import { type Language, labelOf } from "./labels";
import type { Labels } from "./labels/types";

export function phrase(
  name: keyof Labels["phrase"],
  language: Language,
  values: Record<string, string> = {},
): string {
  return fill(labelOf("phrase", name, language), values).text;
}

export function deadlinePhrase(
  name: keyof Labels["phrase"],
  at: string | undefined,
  language: Language,
): string {
  return at
    ? phrase(name, language, {
        deadline: formatDateTime(at),
        date: formatDate(at),
      })
    : "";
}

const DESTINATIONS = ["MOCK_MOMO", "MOCK_BANK", "MOCK_CARD"];

export function destinationText(method: string, language: Language): string {
  return labelOf(
    "refundDestination",
    DESTINATIONS.includes(method) ? method : "OTHER",
    language,
  );
}
