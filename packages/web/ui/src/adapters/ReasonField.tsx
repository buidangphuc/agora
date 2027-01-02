"use client";

import { useEffect, useRef, useState } from "react";

import { Select, type SelectOption } from "./Select";
import { Textarea } from "./Textarea";
import { useFormReset } from "./useFormReset";

const NOTE_MISSING = "Nhập ghi chú.";

export interface Reason {
  code: string;
  note: string;
}

export interface ReasonFieldProps {
  codes: SelectOption[];
  label?: string;
  noteLabel?: string;
  name?: string;
  noteName?: string;
  otherValue?: string;
  noteLimit?: number;
  value?: Reason;
  onValueChange?: (reason: Reason) => void;
  error?: string;
  noteError?: string;
  disabled?: boolean;
}

const NONE: Reason = { code: "", note: "" };

export function ReasonField({
  codes,
  label = "Lý do",
  noteLabel = "Ghi chú",
  name = "reason",
  noteName = "note",
  otherValue = "OTHER",
  noteLimit = 500,
  value,
  onValueChange,
  error,
  noteError,
  disabled,
}: ReasonFieldProps) {
  const [inner, setInner] = useState(NONE);
  const { code, note } = value ?? inner;
  const other = code === otherValue;
  const select = useRef<HTMLSelectElement>(null);
  const box = useRef<HTMLTextAreaElement>(null);

  useFormReset(select, () => setInner(NONE));
  useEffect(() => {
    box.current?.setCustomValidity(
      other && note.trim() === "" ? NOTE_MISSING : "",
    );
  }, [other, note]);

  function change(next: Reason) {
    setInner(next);
    onValueChange?.(next);
  }

  return (
    <div className="space-y-3">
      <Select
        ref={select}
        label={label}
        name={name}
        options={codes}
        placeholder="Chọn lý do"
        required
        disabled={disabled}
        error={error}
        value={code}
        onChange={(e) => change({ code: e.target.value, note })}
      />
      <Textarea
        ref={box}
        label={noteLabel}
        name={noteName}
        limit={noteLimit}
        required={other}
        disabled={disabled}
        error={noteError}
        value={note}
        onValueChange={(next) => change({ code, note: next })}
      />
    </div>
  );
}
