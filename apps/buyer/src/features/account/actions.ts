"use server";

import { Code, ConnectError } from "@connectrpc/connect";
import { revalidatePath } from "next/cache";

import {
  type ActionResult,
  GENERIC_ERROR_MESSAGE,
  fail,
  ok,
} from "@/lib/action-result";
import {
  resendEmailVerification,
  setMyEmail,
  updateMyProfile,
} from "@/lib/gateway/account";
import { revokeSession } from "@/lib/gateway/sessions";
import { errorReason } from "@fe-platform/contract/errors";
import {
  INVALID_DISPLAY_NAME,
  validateDisplayName,
} from "@fe-platform/session/credentials";

const PAGE = "/account/security";

const EMAIL_REFUSALS: Partial<Record<Code, string>> = {
  [Code.PermissionDenied]: "Mật khẩu không đúng.",
  [Code.InvalidArgument]: "Email hoặc mật khẩu không hợp lệ.",
  [Code.ResourceExhausted]:
    "Bạn đã yêu cầu quá nhiều email. Vui lòng thử lại sau.",
  [Code.FailedPrecondition]: "Không có email nào đang chờ xác nhận.",
  [Code.Unauthenticated]: "Phiên đăng nhập đã hết hạn. Vui lòng đăng nhập lại.",
};

function emailRefusal(err: unknown): string {
  const known = err instanceof ConnectError && EMAIL_REFUSALS[err.code];
  return known || GENERIC_ERROR_MESSAGE;
}

export async function setEmailAction(
  email: string,
  currentPassword: string,
): Promise<ActionResult> {
  try {
    await setMyEmail(email.trim(), currentPassword);
  } catch (err) {
    return fail(emailRefusal(err));
  }
  revalidatePath(PAGE);
  return ok();
}

export async function updateProfileAction(
  displayName: string,
): Promise<ActionResult> {
  const invalid = validateDisplayName(displayName);
  if (invalid) return fail(invalid);
  try {
    await updateMyProfile(displayName.trim());
  } catch (err) {
    return fail(
      errorReason(err, "identity") === "DISPLAY_NAME_INVALID"
        ? INVALID_DISPLAY_NAME
        : GENERIC_ERROR_MESSAGE,
    );
  }
  revalidatePath(PAGE);
  return ok();
}

export async function resendEmailAction(): Promise<ActionResult> {
  try {
    await resendEmailVerification();
  } catch (err) {
    if (err instanceof ConnectError && err.code === Code.FailedPrecondition) {
      revalidatePath(PAGE);
    }
    return fail(emailRefusal(err));
  }
  return ok();
}

export async function revokeSessionAction(
  sessionId: string,
): Promise<ActionResult> {
  try {
    await revokeSession(sessionId);
    revalidatePath(PAGE);
    return ok();
  } catch {
    return fail(GENERIC_ERROR_MESSAGE);
  }
}
