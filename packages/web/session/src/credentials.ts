export interface CredentialValues {
  identifier: string;
  password: string;
}

export interface RegisterValues {
  phone: string;
  password: string;
  displayName?: string;
  email?: string;
  acceptTerms?: boolean;
  acceptPrivacy?: boolean;
}

export type CredentialField =
  | "identifier"
  | "phone"
  | "displayName"
  | "email"
  | "password"
  | "acceptTerms"
  | "acceptPrivacy";
export type CredentialErrors = Partial<Record<CredentialField, string>>;

/**
 * What the login and register actions return on a failure: a form-level
 * `error`, `fields` when the server names a field, and the submitted values
 * without the password so the uncontrolled form can restore them.
 */
export interface CredentialState {
  ok: boolean;
  error?: string;
  fields?: CredentialErrors;
  identifier?: string;
  phone?: string;
  displayName?: string;
  email?: string;
}

export function credentialFailure(
  typed: Pick<
    CredentialState,
    "identifier" | "phone" | "displayName" | "email"
  >,
  error: string,
  fields?: CredentialErrors,
): CredentialState {
  return fields
    ? { ok: false, error, fields, ...typed }
    : { ok: false, error, ...typed };
}

export const WRONG_CREDENTIALS =
  "Số điện thoại, email hoặc mật khẩu không chính xác.";
export const LOGIN_BACKOFF =
  "Bạn thử sai nhiều lần, vui lòng đợi vài giây rồi thử lại.";
export const INVALID_PHONE =
  "Vui lòng nhập số điện thoại di động Việt Nam hợp lệ.";
export const INVALID_DISPLAY_NAME =
  "Tên hiển thị dài tối đa 40 ký tự và không chứa ký tự điều khiển.";
export const MAX_DISPLAY_NAME = 40;
export const MIN_PASSWORD = 4;
export const MAX_PASSWORD_BYTES = 72;

const EMAIL_LOCAL = /^[\w!#$%&'*+/=?^`{|}~-]+(\.[\w!#$%&'*+/=?^`{|}~-]+)*$/;
const EMAIL_LABEL = /^[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?$/;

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

const PHONE = /^(?:\+84|0084|84|0)[35789]\d{8}$/;

export function validatePhone(raw: string): string | undefined {
  return PHONE.test(raw.replace(/[ .()-]/g, "")) ? undefined : INVALID_PHONE;
}

export function validateIdentifier(raw: string): string | undefined {
  return raw.includes("@") ? validateEmail(raw) : validatePhone(raw);
}

export function validateDisplayName(raw: string): string | undefined {
  const name = raw.trim();
  return [...name].length > MAX_DISPLAY_NAME ||
    /[\p{Cc}\p{Bidi_Control}]/u.test(name)
    ? INVALID_DISPLAY_NAME
    : undefined;
}

export function validatePassword(password: string): string | undefined {
  if (password.length < MIN_PASSWORD) {
    return `Mật khẩu tối thiểu ${MIN_PASSWORD} ký tự.`;
  }
  return new TextEncoder().encode(password).length > MAX_PASSWORD_BYTES
    ? "Mật khẩu quá dài. Hãy chọn mật khẩu ngắn hơn."
    : undefined;
}

/** Login only requires both fields to be filled. */
export function validateLogin({
  identifier,
  password,
}: CredentialValues): CredentialErrors {
  const errors: CredentialErrors = {};
  if (identifier.trim() === "") {
    errors.identifier = "Vui lòng nhập số điện thoại hoặc email.";
  }
  if (password === "") errors.password = "Vui lòng nhập mật khẩu.";
  return errors;
}

/** Register checks what the server also checks. */
export function validateRegister({
  phone,
  displayName,
  password,
  email,
  acceptTerms,
  acceptPrivacy,
}: RegisterValues): CredentialErrors {
  const errors: CredentialErrors = {};
  const phoneError = validatePhone(phone);
  if (phoneError) errors.phone = phoneError;
  const nameError = validateDisplayName(displayName ?? "");
  if (nameError) errors.displayName = nameError;
  const emailError = validateEmail(email ?? "");
  if (emailError) errors.email = emailError;
  const passwordError = validatePassword(password);
  if (passwordError) errors.password = passwordError;
  if (!acceptTerms) {
    errors.acceptTerms = "Vui lòng đồng ý với Điều khoản sử dụng.";
  }
  if (!acceptPrivacy) {
    errors.acceptPrivacy = "Vui lòng đồng ý với Chính sách bảo mật.";
  }
  return errors;
}
