const INVALID =
  '[aria-invalid="true"], input:invalid, select:invalid, textarea:invalid';
const FOCUSABLE = "input, select, textarea, button, [tabindex]";

/** Puts the focus on the first invalid field of `form`; answers false when every field is right. */
export function focusFirstError(form: HTMLElement): boolean {
  const invalid = form.querySelector<HTMLElement>(INVALID);
  if (!invalid) return false;
  const field = invalid.matches(FOCUSABLE)
    ? invalid
    : invalid.querySelector<HTMLElement>(FOCUSABLE);
  field?.focus();
  return Boolean(field);
}
