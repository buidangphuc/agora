"use client";

import { type RefObject, useActionState } from "react";

import {
  type CredentialState,
  MIN_PASSWORD,
  validateRegister,
} from "@fe-platform/session/credentials";
import { loginPath } from "@fe-platform/session/return-url";
import { useCredentialForm } from "@fe-platform/session/use-credential-form";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { AuthSubmitButton } from "@fe-platform/ui/adapters/AuthSubmitButton";
import { Input } from "@fe-platform/ui/adapters/Input";
import { Link } from "@fe-platform/ui/adapters/Link";
import { Select } from "@fe-platform/ui/adapters/Select";
import { AuthSwitch } from "./AuthPanel";
import { registerAction } from "./actions";

const initial: CredentialState = { ok: false };

const ROLE_OPTIONS = [
  { value: "buyer", label: "Người mua (buyer)" },
  { value: "seller", label: "Người bán (seller)" },
];

function AcceptBox({
  name,
  inputRef,
  error,
  onChange,
  href,
  label,
}: {
  name: string;
  inputRef: RefObject<HTMLInputElement | null>;
  error?: string;
  onChange: () => void;
  href: string;
  label: string;
}) {
  return (
    <div className="flex flex-col gap-1">
      <label className="flex items-start gap-2 text-sm">
        <input
          type="checkbox"
          name={name}
          ref={inputRef}
          aria-invalid={error ? "true" : undefined}
          aria-describedby={error ? `${name}-error` : undefined}
          onChange={onChange}
          className="mt-1"
        />
        <span>
          Tôi đã đọc và chấp nhận{" "}
          <a href={href} target="_blank" rel="noreferrer" className="underline">
            {label}
          </a>
        </span>
      </label>
      {error ? (
        <p id={`${name}-error`} className="text-xs text-text-danger">
          {error}
        </p>
      ) : null}
    </div>
  );
}

export function RegisterForm({
  returnUrl,
  referralRef,
}: {
  returnUrl?: string;
  referralRef?: string;
}) {
  const [state, action] = useActionState(registerAction, initial);
  const form = useCredentialForm(state, validateRegister);

  return (
    <div className="flex flex-col gap-6">
      <form
        action={action}
        onSubmit={form.onSubmit}
        noValidate
        className="flex flex-col gap-5"
      >
        {returnUrl ? (
          <input type="hidden" name="returnUrl" value={returnUrl} />
        ) : null}
        {referralRef ? (
          <input type="hidden" name="ref" value={referralRef} />
        ) : null}
        <Input
          label="Số điện thoại"
          error={form.errors.phone}
          helperText={
            form.errors.phone ? undefined : "Bạn dùng số này để đăng nhập."
          }
          ref={form.phoneRef}
          id="phone"
          name="phone"
          type="tel"
          required
          autoComplete="tel"
          placeholder="0912 345 678"
          onChange={() => form.onChange("phone")}
          onBlur={() => form.onBlur("phone")}
        />

        <Input
          label="Tên hiển thị (không bắt buộc)"
          error={form.errors.displayName}
          helperText={
            form.errors.displayName
              ? undefined
              : "Người khác thấy tên này khi bạn đánh giá hoặc trò chuyện."
          }
          ref={form.displayNameRef}
          id="displayName"
          name="displayName"
          autoComplete="nickname"
          onChange={() => form.onChange("displayName")}
          onBlur={() => form.onBlur("displayName")}
        />

        <Input
          label="Email"
          error={form.errors.email}
          helperText={
            form.errors.email
              ? undefined
              : "Chúng tôi gửi link xác nhận đến địa chỉ này."
          }
          ref={form.emailRef}
          id="email"
          name="email"
          type="email"
          required
          autoComplete="email"
          placeholder="ten@example.com"
          onChange={() => form.onChange("email")}
          onBlur={() => form.onBlur("email")}
        />

        <Input
          label="Mật khẩu"
          error={form.errors.password}
          helperText={
            form.errors.password
              ? undefined
              : `Tối thiểu ${MIN_PASSWORD} ký tự.`
          }
          ref={form.passwordRef}
          id="password"
          name="password"
          type="password"
          required
          autoComplete="new-password"
          placeholder="Chọn mật khẩu"
          onChange={() => form.onChange("password")}
          onBlur={() => form.onBlur("password")}
        />

        <Select
          label="Loại tài khoản"
          id="role"
          name="role"
          defaultValue="buyer"
          options={ROLE_OPTIONS}
        />

        <AcceptBox
          name="acceptTerms"
          inputRef={form.termsRef}
          error={form.errors.acceptTerms}
          onChange={() => form.onChange("acceptTerms")}
          href="/dieu-khoan-su-dung"
          label="Điều khoản sử dụng"
        />
        <AcceptBox
          name="acceptPrivacy"
          inputRef={form.privacyRef}
          error={form.errors.acceptPrivacy}
          onChange={() => form.onChange("acceptPrivacy")}
          href="/chinh-sach-bao-mat"
          label="Chính sách bảo mật"
        />

        {state.error && !form.hasFieldErrors && (
          <Alert type="error" description={state.error} />
        )}

        <AuthSubmitButton>Đăng ký</AuthSubmitButton>
      </form>
      <AuthSwitch prompt="Đã có tài khoản?">
        <Link
          href={loginPath(returnUrl)}
          variant="secondary"
          size="lg"
          fullWidth
        >
          Đăng nhập ngay
        </Link>
      </AuthSwitch>
    </div>
  );
}
