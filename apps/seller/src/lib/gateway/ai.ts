/**
 * Server-side AI data functions. They wrap the gateway AIService RPCs and map
 * proto messages to plain view models (bigint → number) so React components and
 * Server Actions stay free of proto types. The frontend never calls ai
 * directly — every call goes through the gateway (Rule 1).
 */
import "server-only";

import { makeClients } from "./client.js";
import { getToken } from "./session.js";

// gateway builds request-scoped clients carrying the caller's session token.
function gateway() {
  return makeClients(getToken());
}

export interface ViewMagicListing {
  generatedTitle: string;
  generatedDescription: string;
  suggestedCategoryId: string;
  suggestedPriceMin: number;
  suggestedPriceMax: number;
  highlightTags: string[];
  comparableCount: number;
  requestId?: string;
  modelVersion?: string;
}

/** Magic Listing ("tạo tin nhanh"): title hint → SEO title/description/category/price. */
export async function magicListing(
  titleHint: string,
  categoryHint = "",
  imageUrl = "",
): Promise<ViewMagicListing> {
  const res = await gateway().ai.magicListing({
    titleHint,
    categoryHint,
    imageUrl,
  });
  return {
    generatedTitle: res.generatedTitle,
    generatedDescription: res.generatedDescription,
    suggestedCategoryId: res.suggestedCategoryId,
    suggestedPriceMin: Number(res.suggestedPriceMin),
    suggestedPriceMax: Number(res.suggestedPriceMax),
    highlightTags: res.highlightTags,
    comparableCount: res.comparableCount,
    requestId: res.requestId,
    modelVersion: res.modelVersion,
  };
}
