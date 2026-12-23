import { createAiTracker } from "@fe-platform/analytics/ai";

export interface AiProvenance {
  impressionId?: string;
  modelVersion?: string;
}

export const trackAiInteraction = createAiTracker<AiProvenance>({
  attachTo: "item",
  impressionId: (provenance) => provenance.impressionId,
});
