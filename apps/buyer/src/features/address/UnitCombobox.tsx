"use client";

import { plainText } from "@fe-platform/contract/admin-units";
import { Input } from "@fe-platform/ui/adapters/Input";
import { type KeyboardEvent, useEffect, useId, useRef, useState } from "react";

const LISTBOX = { role: "listbox", tabIndex: -1 } as const;
const OPTION = { role: "option", tabIndex: -1 } as const;

export interface UnitOption {
  value: string;
  label: string;
}

export function UnitCombobox({
  label,
  options,
  value,
  onChange,
  error,
  disabled,
  placeholder,
}: {
  label: string;
  options: UnitOption[];
  value: string;
  onChange: (value: string) => void;
  error?: string;
  disabled?: boolean;
  placeholder?: string;
}) {
  const listId = useId();
  const [typed, setTyped] = useState<string | null>(null);
  const [open, setOpen] = useState(false);
  const [active, setActive] = useState(-1);
  const list = useRef<HTMLDivElement>(null);

  const chosen = options.find((o) => o.value === value)?.label ?? "";
  const wanted = plainText(typed ?? "");
  const shown = open
    ? options.filter((o) => plainText(o.label).includes(wanted))
    : [];
  const optionId = (i: number) => `${listId}-${i}`;

  function close() {
    setOpen(false);
    setTyped(null);
    setActive(-1);
  }

  function choose(option: UnitOption) {
    if (option.value !== value) onChange(option.value);
    close();
  }

  useEffect(() => {
    if (!open) return;
    const onKey = (e: globalThis.KeyboardEvent) => {
      if (e.key !== "Escape") return;
      e.preventDefault();
      e.stopPropagation();
      setOpen(false);
      setTyped(null);
      setActive(-1);
    };
    window.addEventListener("keydown", onKey, true);
    return () => window.removeEventListener("keydown", onKey, true);
  }, [open]);

  useEffect(() => {
    if (active < 0) return;
    list.current?.children[active]?.scrollIntoView?.({ block: "nearest" });
  }, [active]);

  function handleKeyDown(e: KeyboardEvent) {
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault();
      if (!open) {
        setOpen(true);
        return;
      }
      if (shown.length === 0) return;
      const step = e.key === "ArrowDown" ? 1 : -1;
      const from = active < 0 && step < 0 ? 0 : active;
      setActive((from + step + shown.length) % shown.length);
    } else if (e.key === "Enter" && open) {
      e.preventDefault();
      const option =
        shown[active] ?? (shown.length === 1 ? shown[0] : undefined);
      if (option) choose(option);
    }
  }

  return (
    <div
      className="relative"
      onBlur={(e) => {
        if (!e.currentTarget.contains(e.relatedTarget)) close();
      }}
    >
      <Input
        label={label}
        required
        error={error}
        disabled={disabled}
        placeholder={placeholder}
        role="combobox"
        aria-expanded={open}
        aria-controls={open ? listId : undefined}
        aria-autocomplete="list"
        aria-activedescendant={active >= 0 ? optionId(active) : undefined}
        autoComplete="off"
        value={typed ?? chosen}
        onChange={(e) => {
          setTyped(e.target.value);
          setActive(-1);
          setOpen(true);
        }}
        onClick={() => setOpen(true)}
        onKeyDown={handleKeyDown}
      />
      {open && (
        <div className="absolute z-40 mt-1 w-full overflow-hidden rounded-lg border border-border-subtle bg-surface-card py-1 shadow-preline-hover">
          {shown.length === 0 && (
            <output className="block px-3 py-2 text-sm text-text-secondary">
              Không tìm thấy kết quả.
            </output>
          )}
          <div
            ref={list}
            id={listId}
            aria-label={label}
            className="max-h-60 overflow-y-auto"
            {...LISTBOX}
          >
            {shown.map((option, i) => (
              <div
                key={option.value}
                id={optionId(i)}
                aria-selected={option.value === value}
                {...OPTION}
                onMouseDown={(e) => e.preventDefault()}
                onClick={() => choose(option)}
                onKeyDown={(e) => {
                  if (e.key === "Enter") choose(option);
                }}
                className={`flex min-h-11 cursor-pointer items-center px-3 text-sm text-text-primary ${
                  i === active ? "bg-primary-50" : "hover:bg-surface-muted"
                }`}
              >
                {option.label}
              </div>
            ))}
          </div>
        </div>
      )}
    </div>
  );
}
