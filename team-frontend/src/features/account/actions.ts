"use server";

import { revalidatePath } from "next/cache";

import {
  type ActionResult,
  GENERIC_ERROR_MESSAGE,
  fail,
  ok,
} from "@/lib/action-result";
import { revokeSession } from "@/lib/gateway/sessions";

export async function revokeSessionAction(
  sessionId: string,
): Promise<ActionResult> {
  try {
    await revokeSession(sessionId);
    revalidatePath("/account/security");
    return ok();
  } catch {
    return fail(GENERIC_ERROR_MESSAGE);
  }
}
