import type { QuoteAnswer } from "@/lib/gateway/undos";

export function goodwillOf(
  answer: QuoteAnswer | null,
): "form" | "none" | "unavailable" {
  if (answer === null || answer.status === "refused") return "none";
  return answer.status === "ok" ? "form" : "unavailable";
}
