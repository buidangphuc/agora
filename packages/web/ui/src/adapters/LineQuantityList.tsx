"use client";

import type React from "react";
import { useId } from "react";
import { QuantityPicker } from "./QuantityPicker";

export interface QuantityLine {
  id: string;
  name: string;
  note?: string;
  image?: React.ReactNode;
  max: number;
  value: number | null;
}

export interface LineQuantityListProps {
  label: string;
  lines: QuantityLine[];
  limitText: (max: number) => string;
  disabled?: boolean;
  onChange: (id: string, value: number) => void;
  onClear?: (id: string) => void;
}

/** One quantity per line of an order; a line with `max` 0 and no number has no picker. */
export function LineQuantityList({
  label,
  lines,
  limitText,
  disabled = false,
  onChange,
  onClear,
}: LineQuantityListProps) {
  const prefix = useId();
  return (
    <ul
      aria-label={label}
      className="m-0 flex list-none flex-col divide-y divide-border-subtle p-0"
    >
      {lines.map((line) => {
        const name = line.note ? `${line.name} (${line.note})` : line.name;
        const limitId = `${prefix}-${line.id}`;
        return (
          <li key={line.id} className="flex flex-wrap items-center gap-3 py-3">
            {line.image}
            <div className="min-w-0 flex-1 basis-40">
              <span className="block break-words text-sm text-text-primary">
                {line.name}
              </span>
              {line.note && (
                <span className="block break-words text-xs text-text-secondary">
                  {line.note}
                </span>
              )}
              <span id={limitId} className="block text-xs text-text-secondary">
                {limitText(line.max)}
              </span>
            </div>
            {(line.max > 0 || (line.value ?? 0) > 0) && (
              <QuantityPicker
                min={0}
                keepAboveMax
                max={line.max}
                value={line.value}
                label={`Số lượng ${name}`}
                itemName={name}
                describedBy={limitId}
                disabled={disabled}
                onChange={(value) => onChange(line.id, value)}
                onClear={onClear && (() => onClear(line.id))}
              />
            )}
          </li>
        );
      })}
    </ul>
  );
}
