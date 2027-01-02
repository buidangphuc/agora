"use client";

import { formatMoney } from "@fe-platform/contract/views/money";
import { type ChangeEvent, useRef, useState } from "react";

import { Input, type InputProps } from "./Input";
import { useFormReset } from "./useFormReset";

export interface MoneyFieldProps
  extends Omit<
    InputProps,
    | "value"
    | "defaultValue"
    | "onChange"
    | "name"
    | "type"
    | "inputMode"
    | "ref"
  > {
  name?: string;
  value?: number | null;
  defaultValue?: number;
  onValueChange?: (value: number | null) => void;
}

const MAX_DIGITS = 15;

const digitsOf = (text: string) => text.replace(/\D/g, "");

const grouped = (digits: string) =>
  digits === "" ? "" : formatMoney(BigInt(digits)).slice(0, -1);

const textOf = (value: number | null | undefined) =>
  value === null || value === undefined
    ? ""
    : grouped(digitsOf(String(Math.trunc(value))));

function caretAfter(text: string, digits: number) {
  let position = 0;
  for (let seen = 0; seen < digits && position < text.length; position++) {
    if (/\d/.test(text[position])) seen++;
  }
  return position;
}

export function MoneyField({
  name,
  value,
  defaultValue,
  onValueChange,
  helperText,
  ...props
}: MoneyFieldProps) {
  const box = useRef<HTMLInputElement>(null);
  const [inner, setInner] = useState(() => textOf(defaultValue));
  const text = value === undefined ? inner : textOf(value);
  const digits = digitsOf(text);

  useFormReset(box, () => setInner(textOf(defaultValue)));

  function change(event: ChangeEvent<HTMLInputElement>) {
    const element = event.target;
    const kind = (event.nativeEvent as InputEvent).inputType ?? "";
    let raw = element.value;
    let caret = element.selectionStart ?? raw.length;
    if (kind === "insertFromPaste") {
      raw = raw.trim().replace(/[.,]\d{1,2}(?=\D*$)/, "");
      caret = Math.min(caret, raw.length);
    }
    let next = digitsOf(raw);
    let before = digitsOf(raw.slice(0, caret)).length;
    if (kind.startsWith("delete") && next === digits) {
      if (kind === "deleteContentForward") {
        next = next.slice(0, before) + next.slice(before + 1);
      } else if (before > 0) {
        next = next.slice(0, before - 1) + next.slice(before);
        before--;
      }
    }
    const zeros = next.length - next.replace(/^0+(?=\d)/, "").length;
    next = next.slice(zeros, zeros + MAX_DIGITS);
    const formatted = grouped(next);
    const position = caretAfter(formatted, Math.max(0, before - zeros));
    element.value = formatted;
    element.setSelectionRange(position, position);
    setInner(formatted);
    onValueChange?.(next === "" ? null : Number(next));
  }

  const readBack = digits === "" ? "" : formatMoney(BigInt(digits));

  return (
    <>
      <Input
        {...props}
        ref={box}
        type="text"
        inputMode="numeric"
        autoComplete="off"
        value={text}
        onChange={change}
        helperText={
          [helperText, readBack].filter(Boolean).join(" · ") || undefined
        }
      />
      {name && (
        <input
          type="hidden"
          name={name}
          value={digits}
          disabled={props.disabled}
        />
      )}
    </>
  );
}
