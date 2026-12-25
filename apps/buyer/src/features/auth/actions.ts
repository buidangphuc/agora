"use server";

import { GENERIC_ERROR_MESSAGE } from "@/lib/action-result";
import { Code, ConnectError } from "@connectrpc/connect";
import { errorReason } from "@fe-platform/contract/errors";
import { isUsableToken } from "@fe-platform/session";
import {
  AUTH_EVENT_COOKIE,
  authEventCookieOptions,
} from "@fe-platform/session/auth-event";
import { cookies, headers } from "next/headers";
import { redirect } from "next/navigation";

import { makeClients } from "@/lib/gateway/client";
import { refreshSession } from "@/lib/gateway/refresh";
import { revokeOwnSession, sessionIdOf } from "@/lib/gateway/revoke";
import { SESSION_COOKIE } from "@/lib/gateway/session";
import {
  REFRESH_COOKIE,
  accessCookieOptions,
  isSecureRequest,
  refreshCookieOptions,
} from "@/lib/gateway/session-cookie";
import { clientContextFrom } from "@fe-platform/gateway-server";

import {
  type CredentialErrors,
  type CredentialState,
  INVALID_DISPLAY_NAME,
  INVALID_PHONE,
  LOGIN_BACKOFF,
  WRONG_CREDENTIALS,
  credentialFailure,
  validateLogin,
  validateRegister,
} from "@fe-platform/session/credentials";
import { safeReturnUrl } from "@fe-platform/session/return-url";

const INVALID_EMAIL = "Vui lòng nhập địa chỉ email hợp lệ.";
const PHONE_TAKEN = "Số điện thoại đã được đăng ký.";
const INVALID_FORM = "Vui lòng kiểm tra lại thông tin đăng ký.";
const REFERRAL_COOKIE = "agora_ref";
const REFERRAL_CODE_RE = /^[A-Za-z0-9_-]{1,32}$/;

function validReferralCode(raw: unknown): string | undefined {
  if (typeof raw !== "string") return undefined;
  const code = raw.trim();
  return REFERRAL_CODE_RE.test(code) ? code : undefined;
}

async function setSession(token: string, refreshToken: string) {
  const jar = await cookies();
  const secure = isSecureRequest(await headers());
  jar.set(SESSION_COOKIE, token, accessCookieOptions(secure));
  if (refreshToken) {
    jar.set(REFRESH_COOKIE, refreshToken, refreshCookieOptions(secure));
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
  try {
    const res = await makeClients(undefined, {
      client: clientContextFrom(await headers()),
    }).auth.login({ identifier, password });
    token = res.result?.token ?? "";
    refreshToken = res.result?.refreshToken ?? "";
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
        `Đăng nhập không thành công: ${GENERIC_ERROR_MESSAGE}`,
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
  await setSession(token, refreshToken);
  (await cookies()).set(
    AUTH_EVENT_COOKIE,
    "login",
    authEventCookieOptions(isSecureRequest(await headers())),
  );
  redirect(safeReturnUrl(String(formData.get("returnUrl") ?? "")));
}

export async function registerAction(
  _prev: CredentialState,
  formData: FormData,
): Promise<CredentialState> {
  const phone = String(formData.get("phone") ?? "").trim();
  const displayName = String(formData.get("displayName") ?? "").trim();
  const email = String(formData.get("email") ?? "").trim();
  const password = String(formData.get("password") ?? "");
  const role = String(formData.get("role") ?? "buyer");
  const jar = await cookies();
  const referralCode =
    validReferralCode(formData.get("ref")) ??
    validReferralCode(jar.get(REFERRAL_COOKIE)?.value) ??
    "";

  const registerFailure = (error: string, fields?: CredentialErrors) =>
    credentialFailure({ phone, displayName, email }, error, fields);

  const invalid = validateRegister({
    phone,
    displayName,
    email,
    password,
    acceptTerms: formData.get("acceptTerms") === "on",
    acceptPrivacy: formData.get("acceptPrivacy") === "on",
  });
  if (Object.keys(invalid).length > 0) {
    return registerFailure(INVALID_FORM, invalid);
  }

  let token = "";
  let refreshToken = "";
  try {
    const res = await makeClients(undefined, {
      client: clientContextFrom(await headers()),
    }).auth.register({
      phone,
      displayName,
      email,
      password,
      role,
      referralCode,
      termsVersion: process.env.NEXT_PUBLIC_LEGAL_TERMS_VERSION ?? "2026-11",
      privacyVersion:
        process.env.NEXT_PUBLIC_PRIVACY_POLICY_VERSION ?? "2026-11",
    });
    token = res.result?.token ?? "";
    refreshToken = res.result?.refreshToken ?? "";
  } catch (err) {
    if (err instanceof ConnectError && err.code === Code.AlreadyExists) {
      return registerFailure(PHONE_TAKEN, { phone: PHONE_TAKEN });
    }
    const reason = errorReason(err, "identity");
    if (reason === "TERMS_OUTDATED" || reason === "PRIVACY_POLICY_OUTDATED") {
      return registerFailure(
        "Điều khoản đã được cập nhật. Vui lòng tải lại trang và đồng ý lại.",
      );
    }
    if (reason === "EMAIL_INVALID") {
      return registerFailure(INVALID_EMAIL, { email: INVALID_EMAIL });
    }
    if (reason === "PHONE_INVALID") {
      return registerFailure(INVALID_PHONE, { phone: INVALID_PHONE });
    }
    if (reason === "DISPLAY_NAME_INVALID") {
      return registerFailure(INVALID_DISPLAY_NAME, {
        displayName: INVALID_DISPLAY_NAME,
      });
    }
    return registerFailure(GENERIC_ERROR_MESSAGE);
  }
  if (!token) return registerFailure("Không nhận được phiên đăng nhập.");
  await setSession(token, refreshToken);
  (await cookies()).set(
    AUTH_EVENT_COOKIE,
    "sign_up",
    authEventCookieOptions(isSecureRequest(await headers())),
  );
  if (jar.get(REFERRAL_COOKIE)) jar.delete(REFERRAL_COOKIE);
  redirect(safeReturnUrl(String(formData.get("returnUrl") ?? "")));
}

export async function logoutAction() {
  const jar = await cookies();
  try {
    const client = clientContextFrom(await headers());
    let bearer: string | undefined;
    const access = jar.get(SESSION_COOKIE)?.value;
    const refresh = jar.get(REFRESH_COOKIE)?.value;
    if (access && isUsableToken(access)) {
      bearer = access;
    } else if (refresh) {
      bearer = (await refreshSession(refresh, client)).token || undefined;
    }
    const sid = bearer ? sessionIdOf(bearer) : undefined;
    if (bearer && sid) await revokeOwnSession(sid, bearer, client);
  } catch {
    // Best effort: logout must always clear the cookies.
  }
  jar.delete(SESSION_COOKIE);
  jar.delete(REFRESH_COOKIE);
  redirect("/");
}
