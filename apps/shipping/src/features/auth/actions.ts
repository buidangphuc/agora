"use server";

import { Code, ConnectError } from "@connectrpc/connect";
import { refusalText } from "@fe-platform/contract/views/refusals";
import {
  clientContextFrom,
  refreshSession,
  revokeOwnSession,
  sessionIdOf,
} from "@fe-platform/gateway-server";
import {
  cookieNames,
  decodePrincipal,
  isSecureRequest,
} from "@fe-platform/session";
import {
  type CredentialState,
  LOGIN_BACKOFF,
  WRONG_CREDENTIALS,
  credentialFailure,
  validateLogin,
} from "@fe-platform/session/credentials";
import { safeReturnUrl } from "@fe-platform/session/return-url";
import { cookies, headers } from "next/headers";
import { redirect } from "next/navigation";

import { makeClients } from "@/lib/clients";
import {
  hasViewScope,
  sessions,
  setMustChangePassword,
  shippingSession,
} from "@/lib/session";

function loginFailure(identifier: string, err: unknown): CredentialState {
  if (!(err instanceof ConnectError)) {
    return credentialFailure(
      { identifier },
      "Không thể kết nối đến máy chủ xác thực.",
    );
  }
  const messages: Partial<Record<Code, string>> = {
    [Code.Unauthenticated]: WRONG_CREDENTIALS,
    [Code.InvalidArgument]: WRONG_CREDENTIALS,
    [Code.ResourceExhausted]: LOGIN_BACKOFF,
    [Code.PermissionDenied]:
      "Tài khoản của bạn đã bị khóa. Vui lòng liên hệ bộ phận hỗ trợ.",
  };
  return credentialFailure(
    { identifier },
    refusalText(err, "shipping") ??
      messages[err.code] ??
      "Đăng nhập không thành công. Vui lòng thử lại.",
  );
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
    return loginFailure(identifier, err);
  }
  if (!token) {
    return credentialFailure(
      { identifier },
      "Không nhận được phiên đăng nhập.",
    );
  }
  await sessions.setSession({ token, refreshToken });
  await setMustChangePassword(mustChange);
  if (mustChange) redirect("/change-password");
  if (!hasViewScope(decodePrincipal(token)?.scopes ?? [])) {
    redirect("/forbidden");
  }
  const returnUrl = safeReturnUrl(String(formData.get("returnUrl") ?? ""));
  redirect(returnUrl === "/" ? "/overview" : returnUrl);
}

export async function logoutAction() {
  const h = await headers();
  const names = cookieNames(shippingSession, isSecureRequest(h));
  const jar = await cookies();
  try {
    const client = clientContextFrom(h);
    const refresh = jar.get(names.refresh)?.value;
    let bearer = await sessions.getToken();
    if (!bearer && refresh) {
      bearer = (await refreshSession(refresh, client)).token || undefined;
    }
    const sid = bearer ? sessionIdOf(bearer) : undefined;
    if (bearer && sid) await revokeOwnSession(sid, bearer, client);
  } catch {}
  await sessions.clearSession();
  await setMustChangePassword(false);
  redirect("/login");
}
