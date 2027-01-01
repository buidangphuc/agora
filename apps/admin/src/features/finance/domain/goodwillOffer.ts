import type { QuoteAnswer } from "@/lib/gateway/undos";

export type GoodwillOffer = "form" | "none" | "unavailable";

export function goodwillOf(answer: QuoteAnswer | null): GoodwillOffer {
  if (answer === null || answer.status === "refused") return "none";
  return answer.status === "ok" ? "form" : "unavailable";
}
