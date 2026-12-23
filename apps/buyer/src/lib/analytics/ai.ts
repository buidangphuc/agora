import { createAiTracker } from "@fe-platform/analytics/ai";

export interface AiProvenance {
  requestId: string;
  modelVersion: string;
}

export const trackAiInteraction = createAiTracker<AiProvenance>({
  attachTo: "event",
  impressionId: (provenance) => provenance.requestId,
});
