import { trackEcommerce } from "./dispatcher";

export type AiSurface =
  | "assistant"
  | "chat_copilot"
  | "magic_listing"
  | "review_summary";
export type AiAction = "shown" | "accepted" | "edited" | "dismissed";

/**
 * How one app reports AI provenance. `attachTo` picks the event itself or its
 * item: "item" always sends an item, with an empty listing id when there is none.
 */
export interface AiTrackerOptions<P> {
  attachTo: "event" | "item";
  impressionId: (provenance: P) => string | undefined;
}

/**
 * Builds the reporter of AI interactions. Only the surface, the action, the
 * provenance and (optionally) the listing id are sent; never free text. A
 * tracker failure never breaks the AI action.
 */
export function createAiTracker<P extends { modelVersion?: string }>({
  attachTo,
  impressionId,
}: AiTrackerOptions<P>) {
  return function trackAiInteraction(
    surface: AiSurface,
    action: AiAction,
    listingId?: string,
    provenance?: P,
  ): void {
    try {
      const requestId = provenance && impressionId(provenance);
      const fields = {
        ...(requestId ? { impressionId: requestId } : {}),
        ...(provenance?.modelVersion
          ? { modelVersion: provenance.modelVersion }
          : {}),
      };
      const onItem = attachTo === "item" ? fields : {};
      const hasItem = Boolean(listingId) || Object.keys(onItem).length > 0;
      trackEcommerce("ai_interaction", {
        properties: { surface, action },
        items: hasItem ? [{ itemId: listingId ?? "", ...onItem }] : undefined,
        ...(attachTo === "event" ? fields : {}),
      });
    } catch {
      // analytics must never break the AI feature
    }
  };
}
