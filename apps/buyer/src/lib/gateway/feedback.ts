import "server-only";

import { makeClients } from "./client.js";
import { getToken } from "./session.js";

export interface ViewFeedbackResult {
  stored: boolean;
}

export async function recordAssistantFeedback(
  requestId: string,
  helpful: boolean,
): Promise<ViewFeedbackResult> {
  const token = getToken();
  if (!token) throw new Error("unauthenticated");
  const res = await makeClients(token).feedback.recordAssistantFeedback({
    requestId,
    helpful,
  });
  return { stored: res.stored };
}
