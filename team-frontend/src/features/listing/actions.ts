"use server";

import { GENERIC_ERROR_MESSAGE } from "@/lib/action-result";
import { createShareLink } from "@/lib/gateway/sharing";

/**
 * Server Action: mint a short share link for a target (e.g. a listing). Wired to
 * team-referral SharingService through the gateway. Returns the short code.
 */
export async function createShareLinkAction(
  targetType: string,
  targetId: string,
): Promise<{ ok: boolean; shortCode?: string; message?: string }> {
  try {
    const shortCode = await createShareLink(targetType, targetId);
    return { ok: true, shortCode };
  } catch {
    return {
      ok: false,
      message: GENERIC_ERROR_MESSAGE,
    };
  }
}
