"use server";

import { Code, ConnectError } from "@connectrpc/connect";
import { errorReason } from "@fe-platform/contract/errors";
import { NO_PERMISSION } from "@fe-platform/contract/views/access";
import { refusalText } from "@fe-platform/contract/views/refusals";
import { clientContextFrom, refreshSession } from "@fe-platform/gateway-server";
import {
  cookieNames,
  decodePrincipal,
  isSecureRequest,
} from "@fe-platform/session";
import { validatePassword } from "@fe-platform/session/credentials";
import { cookies, headers } from "next/headers";
import { redirect } from "next/navigation";

import { makeClients } from "@/lib/clients";
import {
  hasViewScope,
  sessions,
  setMustChangePassword,
  shippingSession,
} from "@/lib/session";

export type ChangePasswordResult =
  | { ok: true }
  | { ok: false; error: string; fieldErrors?: Record<string, string> };

export interface ChangePasswordInput {
  oldPassword: string;
  newPassword: string;
  confirmPassword: string;
}

const FORBIDDEN = NO_PERMISSION;
const GENERAL_ERROR = "Không đổi được mật khẩu";

const fieldFail = (
  fieldErrors: Record<string, string>,
): ChangePasswordResult => ({
  ok: false,
  error: "Dữ liệu không hợp lệ",
  fieldErrors,
});

function invalidInput({
  oldPassword,
  newPassword,
  confirmPassword,
}: ChangePasswordInput): ChangePasswordResult | undefined {
  if (
    typeof oldPassword !== "string" ||
    typeof newPassword !== "string" ||
    typeof confirmPassword !== "string"
  ) {
    return { ok: false, error: GENERAL_ERROR };
  }
  if (oldPassword === "") {
    return fieldFail({ oldPassword: "Vui lòng nhập mật khẩu hiện tại" });
  }
  if (newPassword === "") {
    return fieldFail({ newPassword: "Vui lòng nhập mật khẩu mới" });
  }
  const lengthError = validatePassword(newPassword);
  if (lengthError) return fieldFail({ newPassword: lengthError });
  if (newPassword !== confirmPassword) {
    return fieldFail({ confirmPassword: "Mật khẩu xác nhận không khớp" });
  }
  if (newPassword === oldPassword) {
    return fieldFail({
      newPassword: "Mật khẩu mới phải khác mật khẩu hiện tại",
    });
  }
}

async function signInAgain(): Promise<never> {
  await sessions.clearSession();
  await setMustChangePassword(false);
  redirect("/login");
}

async function changeFailure(err: unknown): Promise<ChangePasswordResult> {
  const words = refusalText(err, "shipping");
  if (words) {
    return errorReason(err, "identity") === "CURRENT_PASSWORD_WRONG"
      ? fieldFail({ oldPassword: words })
      : fieldFail({ newPassword: words });
  }
  if (err instanceof ConnectError) {
    if (err.code === Code.PermissionDenied) {
      return { ok: false, error: FORBIDDEN };
    }
    if (err.code === Code.Unauthenticated) await signInAgain();
    if (err.code === Code.InvalidArgument) {
      return fieldFail({
        newPassword: "Mật khẩu mới không đáp ứng yêu cầu bảo mật",
      });
    }
  }
  return { ok: false, error: GENERAL_ERROR };
}

export async function changePasswordAction(
  input: ChangePasswordInput,
): Promise<ChangePasswordResult> {
  const token = await sessions.requireSession("/change-password");
  const userId = decodePrincipal(token)?.id ?? "";
  const invalid = invalidInput(input);
  if (invalid) return invalid;

  const h = await headers();
  try {
    await makeClients(token, {
      client: clientContextFrom(h),
    }).auth.changePassword({
      userId,
      oldPassword: input.oldPassword,
      newPassword: input.newPassword,
    });
  } catch (err) {
    return changeFailure(err);
  }

  const names = cookieNames(shippingSession, isSecureRequest(h));
  const refresh = (await cookies()).get(names.refresh)?.value;
  if (!refresh) return signInAgain();
  let next = "";
  let nextRefresh = "";
  try {
    const res = await refreshSession(refresh, clientContextFrom(h));
    next = res.token;
    nextRefresh = res.refreshToken;
  } catch {
    return signInAgain();
  }
  if (!next) return signInAgain();
  await sessions.setSession({ token: next, refreshToken: nextRefresh });
  await setMustChangePassword(false);
  redirect(
    hasViewScope(decodePrincipal(next)?.scopes ?? [])
      ? "/overview"
      : "/forbidden",
  );
}
