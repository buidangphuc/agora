"use server";

import { revalidatePath } from "next/cache";

import {
  type ActionResult,
  GENERIC_ERROR_MESSAGE,
  fail,
  ok,
} from "@/lib/action-result";
import {
  type AlertType,
  type DigestFrequency,
  markAllNotificationsRead,
  markNotificationRead,
  subscribeAlert,
  unsubscribeAlert,
  updateNotificationPrefs,
} from "@/lib/gateway/notification";

export async function markNotificationReadAction(
  id: string,
): Promise<ActionResult> {
  if (!id) return fail(GENERIC_ERROR_MESSAGE);
  try {
    await markNotificationRead(id);
    revalidatePath("/notifications");
    return ok();
  } catch {
    return fail(GENERIC_ERROR_MESSAGE);
  }
}

export async function markAllNotificationsReadAction(): Promise<ActionResult> {
  try {
    await markAllNotificationsRead();
    revalidatePath("/notifications");
    return ok();
  } catch {
    return fail(GENERIC_ERROR_MESSAGE);
  }
}

export async function subscribeAlertAction(
  listingId: string,
  type: AlertType,
): Promise<{ ok: boolean; subscriptionId?: string; message?: string }> {
  try {
    const sub = await subscribeAlert(listingId, type);
    revalidatePath(`/listing/${listingId}`);
    revalidatePath("/notifications");
    return { ok: true, subscriptionId: sub?.id };
  } catch {
    return {
      ok: false,
      message: GENERIC_ERROR_MESSAGE,
    };
  }
}

export async function unsubscribeAlertAction(
  subscriptionId: string,
  listingId?: string,
): Promise<{ ok: boolean; message?: string }> {
  try {
    await unsubscribeAlert(subscriptionId);
    if (listingId) revalidatePath(`/listing/${listingId}`);
    revalidatePath("/notifications");
    return { ok: true };
  } catch {
    return {
      ok: false,
      message: GENERIC_ERROR_MESSAGE,
    };
  }
}

/**
 * Cancel one alert subscription from /notifications. Same gateway call as
 * unsubscribeAlertAction, but with the `{ ok, error? }` result shape; the older
 * action keeps its shape for the listing page's AlertToggle.
 */
export async function removeAlertSubscriptionAction(
  subscriptionId: string,
  listingId?: string,
): Promise<ActionResult> {
  try {
    await unsubscribeAlert(subscriptionId);
    if (listingId) revalidatePath(`/listing/${listingId}`);
    revalidatePath("/notifications");
    return ok();
  } catch {
    return fail(GENERIC_ERROR_MESSAGE);
  }
}

export async function updateNotificationPrefsAction(
  typeEnabled: Record<string, boolean>,
  digestFreq: DigestFrequency,
): Promise<ActionResult> {
  try {
    await updateNotificationPrefs(typeEnabled, digestFreq);
    revalidatePath("/notifications");
    return ok();
  } catch {
    return fail(GENERIC_ERROR_MESSAGE);
  }
}
