"use client";

import React, { useId, useRef, useState } from "react";
import { focusRing } from "./focus";

export interface QuantityPickerProps {
  /** Controlled value. */
  value?: number | null;
  /** Uncontrolled initial value (defaults to `min`). */
  defaultValue?: number;
  min?: number;
  max?: number;
  step?: number;
  onChange?: (value: number) => void;
  /** Called when the field is emptied; without it leaving an empty field restores a number. */
  onClear?: () => void;
  disabled?: boolean;
  /** Accessible name of the field. */
  label?: string;
  /** Added to the names of the two buttons. */
  itemName?: string;
  describedBy?: string;
  /** Shows a controlled value above `max` as it is and marks it, until it is lowered. */
  keepAboveMax?: boolean;
  size?: "sm" | "md";
  className?: string;
}

// Tier 3: component tokens.
const stepButton = `inline-flex items-center justify-center bg-surface-card text-text-primary transition duration-150 hover:bg-surface-page active:scale-95 ${focusRing} disabled:opacity-50 disabled:pointer-events-none disabled:cursor-not-allowed cursor-pointer`;
const sizes = {
  sm: { box: "h-8", button: "w-8", input: "w-10 text-xs" },
  md: { box: "h-10", button: "w-10", input: "w-14 text-sm" },
};

const clamp = (n: number, min: number, max: number) =>
  Math.min(max, Math.max(min, n));

/**
 * Ant Design `InputNumber` with steppers (cart / variant quantity). Buttons
 * disable at the bounds, typing clamps to [min, max], ArrowUp/ArrowDown step.
 */
export function QuantityPicker({
  value,
  defaultValue,
  min = 1,
  max = Number.POSITIVE_INFINITY,
  step = 1,
  onChange,
  onClear,
  disabled = false,
  label = "Số lượng",
  itemName,
  describedBy,
  keepAboveMax = false,
  size = "md",
  className = "",
}: QuantityPickerProps) {
  const id = useId();
  const [internal, setInternal] = useState(
    clamp(defaultValue ?? min, min, max),
  );
  const current =
    value === undefined
      ? internal
      : value === null
        ? null
        : clamp(value, min, keepAboveMax ? Number.POSITIVE_INFINITY : max);
  const above = current !== null && current > max;
  const suffix = itemName ? ` ${itemName}` : "";
  const atMin = disabled || (current !== null && current <= min);
  const atMax = disabled || (current !== null && current >= max);
  // While the user is typing the field shows their draft, not the clamped value.
  const [draft, setDraft] = useState<string | null>(null);
  const s = sizes[size];
  // Latest committed value, updated synchronously so rapid events (key repeat,
  // batched updates) step from the right number rather than a stale render.
  const latest = useRef(current);
  latest.current = current;
  const startedEmpty = useRef(value === null);

  const commit = (next: number) => {
    const n = clamp(next, min, max);
    if (value === undefined) setInternal(n);
    if (n !== latest.current) onChange?.(n);
    latest.current = n;
    return n;
  };

  const onType = (raw: string) => {
    const digits = raw.replace(/[^\d]/g, "");
    if (digits === "") {
      setDraft("");
      if (onClear && latest.current !== null) {
        latest.current = null;
        onClear();
      }
      return;
    }
    const typed = Number(digits);
    if (typed > max) {
      commit(max);
      setDraft(null);
      return;
    }
    setDraft(digits);
    if (typed >= min) commit(typed);
  };

  const stepBy = (delta: number) => {
    setDraft(null);
    const from = latest.current;
    if (from === null) commit(delta > 0 ? min + delta : min);
    else commit(from + delta);
  };

  const settle = () => {
    if (draft === null) return;
    if (draft === "") {
      if (!onClear && !startedEmpty.current) commit(min);
    } else if (Number(draft) < min) {
      commit(min);
    }
    setDraft(null);
  };

  return (
    <div
      className={`inline-flex overflow-hidden rounded-lg border ${
        above ? "border-danger" : "border-border-subtle"
      } ${s.box} ${
        disabled ? "opacity-50 cursor-not-allowed" : ""
      } ${className}`}
    >
      <button
        type="button"
        aria-label={`Giảm số lượng${suffix}`}
        aria-controls={id}
        disabled={atMin}
        aria-disabled={atMin ? "true" : undefined}
        onClick={() => stepBy(-step)}
        className={`${stepButton} ${s.button} border-r border-border-subtle`}
      >
        <span aria-hidden="true">−</span>
      </button>
      <input
        id={id}
        type="text"
        inputMode="numeric"
        role="spinbutton"
        aria-label={label}
        aria-valuenow={current ?? undefined}
        aria-invalid={above ? "true" : undefined}
        aria-describedby={describedBy}
        aria-valuemin={min}
        aria-valuemax={Number.isFinite(max) ? max : undefined}
        aria-disabled={disabled ? "true" : undefined}
        disabled={disabled}
        value={draft ?? (current === null ? "" : String(current))}
        onChange={(e) => onType(e.target.value)}
        onBlur={settle}
        onKeyDown={(e) => {
          if (e.key === "ArrowUp") {
            e.preventDefault();
            stepBy(step);
          } else if (e.key === "ArrowDown") {
            e.preventDefault();
            stepBy(-step);
          } else if (e.key === "Enter") {
            settle();
          }
        }}
        className={`${s.input} bg-surface-card text-center text-text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-focus-ring disabled:pointer-events-none`}
      />
      <button
        type="button"
        aria-label={`Tăng số lượng${suffix}`}
        aria-controls={id}
        disabled={atMax}
        aria-disabled={atMax ? "true" : undefined}
        onClick={() => stepBy(step)}
        className={`${stepButton} ${s.button} border-l border-border-subtle`}
      >
        <span aria-hidden="true">+</span>
      </button>
    </div>
  );
}
