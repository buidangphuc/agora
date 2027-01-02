"use client";

import { formatMoney } from "@fe-platform/contract/views/money";
import {
  type ChangeEvent,
  type ClipboardEvent,
  type DragEvent,
  useRef,
  useState,
} from "react";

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
  typeof value === "number" && Number.isSafeInteger(value) && value >= 0
    ? grouped(String(value))
    : "";

function insertedDigits(text: string) {
  const amount = text
    .trim()
    .replace(/^(₫|VNĐ|VND)|(đ|₫|VNĐ|VND)$/gi, "")
    .replace(/\s/g, "");
  if (!/^[.,]?\d+([.,]\d+)*[.,]?$/.test(amount)) return null;
  return digitsOf(amount.replace(/[.,]\d{1,2}$/, ""));
}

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
  onPaste,
  onDrop,
  ...props
}: MoneyFieldProps) {
  const box = useRef<HTMLInputElement>(null);
  const [inner, setInner] = useState(() => textOf(defaultValue));
  const text = value === undefined ? inner : textOf(value);
  const digits = digitsOf(text);

  useFormReset(box, () => setInner(textOf(defaultValue)));

  function apply(element: HTMLInputElement, next: string, before: number) {
    const zeros = next.length - next.replace(/^0+(?=\d)/, "").length;
    const amount = next.slice(zeros);
    if (amount.length > MAX_DIGITS) {
      const caret = caretAfter(
        text,
        Math.max(0, digits.length - next.length + before),
      );
      element.value = text;
      element.setSelectionRange(caret, caret);
      return;
    }
    const formatted = grouped(amount);
    const position = caretAfter(formatted, Math.max(0, before - zeros));
    element.value = formatted;
    element.setSelectionRange(position, position);
    setInner(formatted);
    onValueChange?.(amount === "" ? null : Number(amount));
  }

  function change(event: ChangeEvent<HTMLInputElement>) {
    const element = event.target;
    const kind = (event.nativeEvent as InputEvent).inputType ?? "";
    const raw = element.value;
    const caret = element.selectionStart ?? raw.length;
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
    apply(element, next, before);
  }

  function insert(element: HTMLInputElement, data: string, all: boolean) {
    if (element.readOnly || element.disabled) return;
    const added = insertedDigits(data);
    if (added === null) return;
    const start = all ? 0 : (element.selectionStart ?? text.length);
    const end = all ? text.length : (element.selectionEnd ?? start);
    const head = digitsOf(text.slice(0, start));
    apply(
      element,
      head + added + digitsOf(text.slice(end)),
      head.length + added.length,
    );
  }

  function paste(event: ClipboardEvent<HTMLInputElement>) {
    onPaste?.(event);
    if (event.defaultPrevented) return;
    event.preventDefault();
    insert(event.currentTarget, event.clipboardData.getData("text"), false);
  }

  function drop(event: DragEvent<HTMLInputElement>) {
    onDrop?.(event);
    if (event.defaultPrevented) return;
    event.preventDefault();
    const element = event.currentTarget;
    insert(
      element,
      event.dataTransfer.getData("text"),
      element.selectionStart === element.selectionEnd,
    );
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
        onPaste={paste}
        onDrop={drop}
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
