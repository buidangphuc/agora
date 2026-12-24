export interface CredentialValues {
  username: string;
  password: string;
}

export interface RegisterValues extends CredentialValues {
  email?: string;
  acceptTerms?: boolean;
  acceptPrivacy?: boolean;
}

export type CredentialField =
  | "username"
  | "email"
  | "password"
  | "acceptTerms"
  | "acceptPrivacy";
export type CredentialErrors = Partial<Record<CredentialField, string>>;

/**
 * What the login and register actions return on a failure: a form-level
 * `error`, `fields` when the server names a field, and the submitted username
 * and email so the uncontrolled form can restore them.
 */
export interface CredentialState {
  ok: boolean;
  error?: string;
  fields?: CredentialErrors;
  username?: string;
  email?: string;
}

export function credentialFailure(
  username: string,
  error: string,
  fields?: CredentialErrors,
): CredentialState {
  return fields
    ? { ok: false, error, fields, username }
    : { ok: false, error, username };
}

export const MIN_USERNAME = 3;
export const MIN_PASSWORD = 4;

const EMAIL_LOCAL = /^[\w!#$%&'*+/=?^`{|}~-]+(\.[\w!#$%&'*+/=?^`{|}~-]+)*$/;
const EMAIL_LABEL = /^[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?$/;

/** The address rules of the identity service; returns the message for an invalid address. */
export function validateEmail(raw: string): string | undefined {
  const email = raw.trim();
  const at = email.indexOf("@");
  const local = email.slice(0, Math.max(at, 0));
  const labels = email.slice(at + 1).split(".");
  const valid =
    email.length <= 254 &&
    local.length <= 64 &&
    EMAIL_LOCAL.test(local) &&
    labels.length > 1 &&
    labels.every((label) => EMAIL_LABEL.test(label));
  return valid ? undefined : "Vui lòng nhập địa chỉ email hợp lệ.";
}

/** Login only requires both fields to be filled. */
export function validateLogin({
  username,
  password,
}: CredentialValues): CredentialErrors {
  const errors: CredentialErrors = {};
  if (username.trim() === "") errors.username = "Vui lòng nhập tên đăng nhập.";
  if (password === "") errors.password = "Vui lòng nhập mật khẩu.";
  return errors;
}

/** Register enforces the minimum lengths (3 / 4) the server also checks. */
export function validateRegister({
  username,
  password,
  email,
  acceptTerms,
  acceptPrivacy,
}: RegisterValues): CredentialErrors {
  const errors: CredentialErrors = {};
  if (username.trim().length < MIN_USERNAME) {
    errors.username = `Tên đăng nhập tối thiểu ${MIN_USERNAME} ký tự.`;
  }
  const emailError = validateEmail(email ?? "");
  if (emailError) errors.email = emailError;
  if (password.length < MIN_PASSWORD) {
    errors.password = `Mật khẩu tối thiểu ${MIN_PASSWORD} ký tự.`;
  }
  if (!acceptTerms) {
    errors.acceptTerms = "Vui lòng đồng ý với Điều khoản sử dụng.";
  }
  if (!acceptPrivacy) {
    errors.acceptPrivacy = "Vui lòng đồng ý với Chính sách bảo mật.";
  }
  return errors;
}
