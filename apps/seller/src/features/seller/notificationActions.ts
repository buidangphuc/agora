"use server";

import { revalidatePath } from "next/cache";

import { type ActionResult, fail, ok } from "@/lib/action-result";
import {
  markAllNotificationsRead,
  markNotificationRead,
} from "@/lib/gateway/notification";

async function mark(call: () => Promise<void>): Promise<ActionResult> {
  try {
    await call();
  } catch {
    return fail("Không đánh dấu được thông báo. Vui lòng thử lại.");
  }
  revalidatePath("/seller", "layout");
  return ok();
}

export async function markNotificationReadAction(
  id: string,
): Promise<ActionResult> {
  return mark(() => markNotificationRead(id));
}

export async function markAllNotificationsReadAction(): Promise<ActionResult> {
  return mark(markAllNotificationsRead);
}
