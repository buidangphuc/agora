"use server";

import { refusalText } from "@fe-platform/contract/views/refusals";
import { revalidatePath } from "next/cache";

import { type ActionResult, fail, ok } from "@/lib/action-result";
import {
  markAllNotificationsRead,
  markNotificationRead,
} from "@/lib/gateway/notification";

async function mark(call: () => Promise<void>): Promise<ActionResult> {
  try {
    await call();
  } catch (err) {
    return fail(
      refusalText(err, "seller") ??
        "Không đánh dấu được thông báo. Vui lòng thử lại.",
    );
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
