"use server";

import { GENERIC_ERROR_MESSAGE } from "@/lib/action-result";
import { Code, ConnectError } from "@connectrpc/connect";
import { isUsableToken } from "@fe-platform/session";
import { cookies, headers } from "next/headers";
import { redirect } from "next/navigation";

import { makeClients } from "@/lib/gateway/client";
import { clientContextFrom } from "@/lib/gateway/client-context";
import { refreshSession } from "@/lib/gateway/refresh";
import { revokeOwnSession, sessionIdOf } from "@/lib/gateway/revoke";
import { SESSION_COOKIE } from "@/lib/gateway/session";
import {
  REFRESH_COOKIE,
  accessCookieOptions,
  isSecureRequest,
  refreshCookieOptions,
} from "@/lib/gateway/session-cookie";

import {
  type CredentialErrors,
  validateLogin,
  validateRegister,
} from "./domain/validation";
import { safeReturnUrl } from "./returnUrl";

/**
 * Result of loginAction / registerAction. On success they redirect (the one
 * documented exception to the `{ ok, error?, data? }` action contract:
 * redirect() throws and never returns); on failure they resolve with
 * `ok: false`, a form-level `error` and, when the server names a field,
 * `fields` for that FormItem's help text.
 */
export interface AuthState {
  ok: boolean;
  error?: string;
  fields?: CredentialErrors;
  // The username that was submitted, so the form can restore it after a
  // failure without keeping the input controlled (see useCredentialForm).
  username?: string;
}

function failure(
  username: string,
  error: string,
  fields?: CredentialErrors,
): AuthState {
  return fields
    ? { ok: false, error, fields, username }
    : { ok: false, error, username };
}

const AUTH_EVT_COOKIE = "agora_auth_evt";
const REFERRAL_COOKIE = "agora_ref";
const REFERRAL_CODE_RE = /^[A-Za-z0-9_-]{1,32}$/;

function validReferralCode(raw: unknown): string | undefined {
  if (typeof raw !== "string") return undefined;
  const code = raw.trim();
  return REFERRAL_CODE_RE.test(code) ? code : undefined;
}

const AUTH_EVT_OPTS = (secure: boolean) =>
  ({
    maxAge: 60,
    sameSite: "lax",
    path: "/",
    httpOnly: false,
    secure,
  }) as const;

async function setSession(token: string, refreshToken: string) {
  const jar = await cookies();
  const secure = isSecureRequest(await headers());
  jar.set(SESSION_COOKIE, token, accessCookieOptions(secure));
  if (refreshToken) {
    jar.set(REFRESH_COOKIE, refreshToken, refreshCookieOptions(secure));
  }
}

export async function loginAction(
  _prev: AuthState,
  formData: FormData,
): Promise<AuthState> {
  const username = String(formData.get("username") ?? "").trim();
  const password = String(formData.get("password") ?? "");

  const missing = validateLogin({ username, password });
  if (Object.keys(missing).length > 0) {
    return failure(
      username,
      "Vui lòng nhập đầy đủ thông tin đăng nhập.",
      missing,
    );
  }

  let token = "";
  let refreshToken = "";
  try {
    const res = await makeClients(undefined, {
      client: clientContextFrom(await headers()),
    }).auth.login({ username, password });
    token = res.result?.token ?? "";
    refreshToken = res.result?.refreshToken ?? "";
  } catch (err) {
    if (err instanceof ConnectError) {
      if (
        err.code === Code.Unauthenticated ||
        err.code === Code.InvalidArgument
      ) {
        return failure(
          username,
          "Tên đăng nhập hoặc mật khẩu không chính xác.",
        );
      }
      if (err.code === Code.PermissionDenied) {
        return failure(
          username,
          "Tài khoản của bạn đã bị khóa. Vui lòng liên hệ bộ phận hỗ trợ.",
        );
      }
      return failure(
        username,
        `Đăng nhập không thành công: ${GENERIC_ERROR_MESSAGE}`,
      );
    }
    return failure(username, "Không thể kết nối đến máy chủ xác thực.");
  }
  if (!token) return failure(username, "Không nhận được phiên đăng nhập.");
  await setSession(token, refreshToken);
  (await cookies()).set(
    AUTH_EVT_COOKIE,
    "login",
    AUTH_EVT_OPTS(isSecureRequest(await headers())),
  );
  redirect(safeReturnUrl(String(formData.get("returnUrl") ?? "")));
}

export async function registerAction(
  _prev: AuthState,
  formData: FormData,
): Promise<AuthState> {
  const username = String(formData.get("username") ?? "").trim();
  const password = String(formData.get("password") ?? "");
  const role = String(formData.get("role") ?? "buyer");
  const jar = await cookies();
  const referralCode =
    validReferralCode(formData.get("ref")) ??
    validReferralCode(jar.get(REFERRAL_COOKIE)?.value) ??
    "";

  const invalid = validateRegister({
    username,
    password,
    acceptTerms: formData.get("acceptTerms") === "on",
    acceptPrivacy: formData.get("acceptPrivacy") === "on",
  });
  if (Object.keys(invalid).length > 0) {
    return failure(
      username,
      "Tên đăng nhập ≥ 3 ký tự, mật khẩu ≥ 4 ký tự.",
      invalid,
    );
  }

  let token = "";
  let refreshToken = "";
  try {
    const res = await makeClients(undefined, {
      client: clientContextFrom(await headers()),
    }).auth.register({
      username,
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
      return failure(username, "Tên đăng nhập đã tồn tại.", {
        username: "Tên đăng nhập đã tồn tại.",
      });
    }
    if (
      err instanceof ConnectError &&
      err.code === Code.InvalidArgument &&
      /terms_version|privacy_version/.test(err.message)
    ) {
      return failure(
        username,
        "Điều khoản đã được cập nhật. Vui lòng tải lại trang và đồng ý lại.",
      );
    }
    return failure(username, GENERIC_ERROR_MESSAGE);
  }
  if (!token) return failure(username, "Không nhận được phiên đăng nhập.");
  await setSession(token, refreshToken);
  (await cookies()).set(
    AUTH_EVT_COOKIE,
    "sign_up",
    AUTH_EVT_OPTS(isSecureRequest(await headers())),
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
