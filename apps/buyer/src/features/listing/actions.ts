"use server";

import { GENERIC_ERROR_MESSAGE } from "@/lib/action-result";
import { createShareLink } from "@/lib/gateway/sharing";
import type { ShareTargetType } from "@fe-platform/contract/platform/sharing/v1/sharing_pb";

/**
 * Server Action: mint a short share link for a target (e.g. a listing). Wired to
 * referral SharingService through the gateway. Returns the short code.
 */
export async function createShareLinkAction(
  target: ShareTargetType,
  targetId: string,
): Promise<{ ok: boolean; shortCode?: string; message?: string }> {
  try {
    const shortCode = await createShareLink(target, targetId);
    return { ok: true, shortCode };
  } catch {
    return {
      ok: false,
      message: GENERIC_ERROR_MESSAGE,
    };
  }
}
