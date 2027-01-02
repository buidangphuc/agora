import { labelOf } from "@fe-platform/contract/views/labels";
import type { LabelSet } from "@fe-platform/contract/views/labels/types";

type Codes = Record<number, string>;

export const isReason = (codes: Codes, code: unknown): boolean =>
  typeof code === "number" && code > 0 && Object.hasOwn(codes, code);

export const reasonOptions = (codes: Codes, set: LabelSet) =>
  Object.keys(codes)
    .map(Number)
    .filter((code) => code > 0)
    .map((code) => ({
      value: String(code),
      label: labelOf(set, codes[code]),
    }));

export function noteError(
  note: string,
  required: boolean,
  max: number,
): string | undefined {
  const length = [...note.trim()].length;
  if (required && length === 0) return "Vui lòng nhập ghi chú.";
  return length > max ? `Ghi chú tối đa ${max} ký tự.` : undefined;
}
