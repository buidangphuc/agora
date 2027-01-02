"use client";

import { components } from "@fe-platform/tokens";
import {
  type ComponentPropsWithRef,
  useId,
  useImperativeHandle,
  useRef,
  useState,
} from "react";

import { cx } from "../cx";
import { useFormReset } from "./useFormReset";

const { input, field } = components;

export interface TextareaProps
  extends Omit<
    ComponentPropsWithRef<"textarea">,
    | "className"
    | "style"
    | "value"
    | "defaultValue"
    | "onChange"
    | "maxLength"
    | "children"
  > {
  label: string;
  value?: string;
  defaultValue?: string;
  onValueChange?: (value: string) => void;
  limit?: number;
  helperText?: string;
  error?: string;
}

const count = (text: string) => [...text].length;

function clamp(next: string, caret: number, limit: number) {
  const excess = count(next) - limit;
  const head = [...next.slice(0, caret)];
  const kept = head.slice(0, Math.max(0, head.length - excess)).join("");
  const text = [...(kept + next.slice(caret))].slice(0, limit).join("");
  return { text, caret: Math.min(kept.length, text.length) };
}

export function Textarea({
  label,
  value,
  defaultValue = "",
  onValueChange,
  limit,
  helperText,
  error,
  id,
  required,
  disabled,
  rows = 3,
  ref,
  ...props
}: TextareaProps) {
  const auto = useId();
  const textareaId = id ?? auto;
  const helpId = `${textareaId}-help`;
  const errorId = `${textareaId}-error`;
  const countId = `${textareaId}-count`;
  const box = useRef<HTMLTextAreaElement>(null);
  const [inner, setInner] = useState(defaultValue);
  const current = value ?? inner;
  const composing = useRef(false);
  const accepted = useRef(current);
  if (!composing.current) accepted.current = current;

  useImperativeHandle(ref, () => box.current as HTMLTextAreaElement, []);
  useFormReset(box, () => setInner(defaultValue));

  function take(element: HTMLTextAreaElement) {
    let next = element.value;
    if (
      limit !== undefined &&
      !composing.current &&
      count(next) > limit &&
      count(next) > count(accepted.current)
    ) {
      const fit = clamp(next, element.selectionStart, limit);
      next = fit.text;
      element.value = next;
      element.setSelectionRange(fit.caret, fit.caret);
    }
    setInner(next);
    onValueChange?.(next);
  }

  const describedBy =
    [helperText && helpId, error && errorId, limit !== undefined && countId]
      .filter(Boolean)
      .join(" ") || undefined;

  return (
    <div className="flex flex-col gap-1">
      <label htmlFor={textareaId} className={field.label}>
        {label}
        {required && (
          <span aria-hidden="true" className={field.required}>
            *
          </span>
        )}
      </label>
      <textarea
        {...props}
        ref={box}
        id={textareaId}
        rows={rows}
        required={required}
        disabled={disabled}
        value={current}
        aria-invalid={error ? true : undefined}
        aria-describedby={describedBy}
        onChange={(e) => take(e.target)}
        onCompositionStart={() => {
          composing.current = true;
        }}
        onCompositionEnd={(e) => {
          composing.current = false;
          take(e.currentTarget);
        }}
        className={cx(
          input.base,
          input.border[error ? "invalid" : "normal"],
          input.fill[disabled ? "disabled" : "normal"],
        )}
      />
      {helperText && (
        <p id={helpId} className={field.help}>
          {helperText}
        </p>
      )}
      {error && (
        <p id={errorId} className={field.error}>
          {error}
        </p>
      )}
      {limit !== undefined && (
        <p id={countId} className={cx(field.help, "text-right")}>
          {count(current)}/{limit}
        </p>
      )}
    </div>
  );
}
