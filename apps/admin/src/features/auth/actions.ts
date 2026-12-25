"use server";

import { Code, ConnectError } from "@connectrpc/connect";
import { isUsableToken } from "@fe-platform/session";
import { cookies, headers } from "next/headers";
import { redirect } from "next/navigation";

import { ADMIN_HOME } from "@/components/shell/nav";

import { makeClients } from "@/lib/gateway/client";
import { refreshSession } from "@/lib/gateway/refresh";
import { revokeOwnSession, sessionIdOf } from "@/lib/gateway/revoke";
import { scopesOfToken } from "@/lib/gateway/scopes";
import {
  accessCookieOptions,
  deletedCookie,
  isSecureRequest,
  mustChangeCookieName,
  refreshCookieOptions,
  sessionCookieNames,
} from "@/lib/gateway/session-cookie";
import { clientContextFrom } from "@fe-platform/gateway-server";

import {
  type CredentialState,
  LOGIN_BACKOFF,
  WRONG_CREDENTIALS,
  credentialFailure,
  validateLogin,
} from "@fe-platform/session/credentials";
import { safeReturnUrl } from "@fe-platform/session/return-url";

async function setSession(
  token: string,
  refreshToken: string,
  mustChange: boolean,
) {
  const h = await headers();
  const secure = isSecureRequest(h);
  const names = sessionCookieNames(h);
  const jar = await cookies();
  jar.set(names.access, token, accessCookieOptions(secure));
  if (refreshToken) {
    jar.set(names.refresh, refreshToken, refreshCookieOptions(secure));
  }
  if (mustChange) {
    jar.set(mustChangeCookieName(names), "1", refreshCookieOptions(secure));
  } else {
    jar.delete(deletedCookie(mustChangeCookieName(names), secure));
  }
}

export async function loginAction(
  _prev: CredentialState,
  formData: FormData,
): Promise<CredentialState> {
  const identifier = String(formData.get("identifier") ?? "").trim();
  const password = String(formData.get("password") ?? "");

  const missing = validateLogin({ identifier, password });
  if (Object.keys(missing).length > 0) {
    return credentialFailure(
      { identifier },
      "Vui lòng nhập đầy đủ thông tin đăng nhập.",
      missing,
    );
  }

  let token = "";
  let refreshToken = "";
  let mustChange = false;
  try {
    const res = await makeClients(undefined, {
      client: clientContextFrom(await headers()),
    }).auth.login({ identifier, password });
    token = res.result?.token ?? "";
    refreshToken = res.result?.refreshToken ?? "";
    mustChange = res.result?.mustChangePassword ?? false;
  } catch (err) {
    if (err instanceof ConnectError) {
      if (
        err.code === Code.Unauthenticated ||
        err.code === Code.InvalidArgument
      ) {
        return credentialFailure({ identifier }, WRONG_CREDENTIALS);
      }
      if (err.code === Code.ResourceExhausted) {
        return credentialFailure({ identifier }, LOGIN_BACKOFF);
      }
      if (err.code === Code.PermissionDenied) {
        return credentialFailure(
          { identifier },
          "Tài khoản của bạn đã bị khóa. Vui lòng liên hệ bộ phận hỗ trợ.",
        );
      }
      return credentialFailure(
        { identifier },
        "Đăng nhập không thành công. Vui lòng thử lại.",
      );
    }
    return credentialFailure(
      { identifier },
      "Không thể kết nối đến máy chủ xác thực.",
    );
  }
  if (!token)
    return credentialFailure(
      { identifier },
      "Không nhận được phiên đăng nhập.",
    );
  await setSession(token, refreshToken, mustChange);
  if (mustChange) redirect("/change-password");
  const returnUrl = safeReturnUrl(String(formData.get("returnUrl") ?? ""));
  if (returnUrl === "/" || returnUrl === ADMIN_HOME) {
    const scopes = scopesOfToken(token) ?? [];
    if (scopes.includes("eval.label") && !scopes.includes("admin")) {
      redirect("/label");
    }
  }
  redirect(returnUrl);
}

export async function logoutAction() {
  const h = await headers();
  const secure = isSecureRequest(h);
  const names = sessionCookieNames(h);
  const jar = await cookies();
  try {
    const client = clientContextFrom(h);
    let bearer: string | undefined;
    const access = jar.get(names.access)?.value;
    const refresh = jar.get(names.refresh)?.value;
    if (access && isUsableToken(access)) {
      bearer = access;
    } else if (refresh) {
      bearer = (await refreshSession(refresh, client)).token || undefined;
    }
    const sid = bearer ? sessionIdOf(bearer) : undefined;
    if (bearer && sid) await revokeOwnSession(sid, bearer, client);
  } catch {}
  jar.delete(deletedCookie(names.access, secure));
  jar.delete(deletedCookie(names.refresh, secure));
  redirect("/login");
}
