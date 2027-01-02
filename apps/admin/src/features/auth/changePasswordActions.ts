"use server";

import { Code, ConnectError } from "@connectrpc/connect";
import { NO_PERMISSION } from "@fe-platform/contract/views/access";
import { errorText, refusalText } from "@fe-platform/contract/views/refusals";
import { cookies, headers } from "next/headers";
import { redirect } from "next/navigation";

import { startPageFor } from "@/domain/areas";
import { makeClients } from "@/lib/gateway/client";
import { refreshSession } from "@/lib/gateway/refresh";
import { scopesOfToken } from "@/lib/gateway/scopes";
import { getPrincipal, getToken } from "@/lib/gateway/session";
import {
  accessCookieOptions,
  deletedCookie,
  isSecureRequest,
  mustChangeCookieName,
  refreshCookieOptions,
  sessionCookieNames,
} from "@/lib/gateway/session-cookie";
import { errorReason } from "@fe-platform/contract/errors";
import { clientContextFrom } from "@fe-platform/gateway-server";
import { validatePassword } from "@fe-platform/session/credentials";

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

export async function changePasswordAction(
  input: ChangePasswordInput,
): Promise<ChangePasswordResult> {
  const principal = getPrincipal();
  if (!principal) return redirect("/login");
  const { userId, oldPassword, newPassword, confirmPassword } =
    input as ChangePasswordInput & { userId?: string };
  if (userId !== undefined && userId !== principal.id) {
    return { ok: false, error: FORBIDDEN };
  }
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

  const h = await headers();
  try {
    await makeClients(getToken(), {
      client: clientContextFrom(h),
    }).auth.changePassword({
      userId: principal.id,
      oldPassword,
      newPassword,
    });
  } catch (err) {
    const words = refusalText(err, "admin");
    if (words && errorReason(err, "identity") !== "CURRENT_PASSWORD_WRONG") {
      return { ok: false, error: words };
    }
    if (errorReason(err, "identity") === "CURRENT_PASSWORD_WRONG") {
      return fieldFail({ oldPassword: errorText(err, "admin") });
    }
    if (err instanceof ConnectError) {
      if (err.code === Code.PermissionDenied) {
        return { ok: false, error: FORBIDDEN };
      }
      if (err.code === Code.Unauthenticated) return redirect("/login");
      if (err.code === Code.InvalidArgument) {
        return fieldFail({
          newPassword: "Mật khẩu mới không đáp ứng yêu cầu bảo mật",
        });
      }
    }
    return { ok: false, error: GENERAL_ERROR };
  }

  const names = sessionCookieNames(h);
  const jar = await cookies();
  const refresh = jar.get(names.refresh)?.value;
  if (!refresh) return redirect("/login");
  let token = "";
  let refreshToken = "";
  try {
    const res = await refreshSession(refresh, clientContextFrom(h));
    token = res.token;
    refreshToken = res.refreshToken;
  } catch {
    return redirect("/login");
  }
  if (!token) return redirect("/login");
  const secure = isSecureRequest(h);
  jar.set(names.access, token, accessCookieOptions(secure));
  if (refreshToken) {
    jar.set(names.refresh, refreshToken, refreshCookieOptions(secure));
  }
  jar.delete(deletedCookie(mustChangeCookieName(names), secure));
  const scopes = scopesOfToken(token) ?? [];
  return redirect(startPageFor(scopes) ?? "/no-permission");
}
