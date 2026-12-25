"use client";

import { type FormEvent, useEffect, useRef, useState } from "react";

import type {
  CredentialErrors,
  CredentialField,
  CredentialState,
  CredentialValues,
  RegisterValues,
} from "./credentials";

/**
 * Client-side state shared by the login and register forms: uncontrolled text
 * fields (restored from the server result after a failed attempt) and password
 * (cleared), validation on submit and on blur, field help from the server, and
 * focus on the first invalid control. The inputs stay uncontrolled so React
 * hydration never overwrites what the user typed before the page was
 * interactive.
 */
export function useCredentialForm(
  state: CredentialState,
  validate: (values: RegisterValues & CredentialValues) => CredentialErrors,
) {
  const [errors, setErrors] = useState<CredentialErrors>({});
  const identifierRef = useRef<HTMLInputElement>(null);
  const phoneRef = useRef<HTMLInputElement>(null);
  const displayNameRef = useRef<HTMLInputElement>(null);
  const emailRef = useRef<HTMLInputElement>(null);
  const passwordRef = useRef<HTMLInputElement>(null);
  const termsRef = useRef<HTMLInputElement>(null);
  const privacyRef = useRef<HTMLInputElement>(null);

  // A new server result: show any field help it names, and clear the password.
  useEffect(() => {
    if (state.ok || !state.error) return;
    setErrors(state.fields ?? {});
    if (passwordRef.current) passwordRef.current.value = "";
    for (const [ref, typed] of [
      [identifierRef, state.identifier],
      [phoneRef, state.phone],
      [displayNameRef, state.displayName],
      [emailRef, state.email],
    ] as const) {
      if (ref.current && typed !== undefined) ref.current.value = typed;
    }
  }, [state]);

  function values(): RegisterValues & CredentialValues {
    return {
      identifier: identifierRef.current?.value ?? "",
      phone: phoneRef.current?.value ?? "",
      displayName: displayNameRef.current?.value ?? "",
      email: emailRef.current?.value ?? "",
      password: passwordRef.current?.value ?? "",
      acceptTerms: termsRef.current?.checked ?? false,
      acceptPrivacy: privacyRef.current?.checked ?? false,
    };
  }

  function onSubmit(event: FormEvent<HTMLFormElement>) {
    const found = validate(values());
    setErrors(found);
    if (Object.keys(found).length === 0) return;
    // Stops the form action: no request is sent.
    event.preventDefault();
    const inOrder = [
      [found.identifier, identifierRef],
      [found.phone, phoneRef],
      [found.displayName, displayNameRef],
      [found.email, emailRef],
      [found.password, passwordRef],
      [found.acceptTerms, termsRef],
      [found.acceptPrivacy, privacyRef],
    ] as const;
    inOrder.find(([error]) => error)?.[1].current?.focus();
  }

  function onBlur(field: CredentialField) {
    const found = validate(values());
    setErrors((prev) => ({ ...prev, [field]: found[field] }));
  }

  function onChange(field: CredentialField) {
    setErrors((prev) => (prev[field] ? { ...prev, [field]: undefined } : prev));
  }

  return {
    errors,
    identifierRef,
    phoneRef,
    displayNameRef,
    emailRef,
    passwordRef,
    termsRef,
    privacyRef,
    onSubmit,
    onBlur,
    onChange,
    hasFieldErrors: Object.values(errors).some(Boolean),
  };
}
