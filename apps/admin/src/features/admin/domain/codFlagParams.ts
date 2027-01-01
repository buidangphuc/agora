import { labelOf } from "@fe-platform/contract/views/labels";

export const COD_FLAG_FILTERS = [
  { status: "OPEN", label: labelOf("sellerCodFlagStatus", "OPEN") },
  { status: "RESOLVED", label: labelOf("sellerCodFlagStatus", "RESOLVED") },
] as const;

export type CodFlagFilter = (typeof COD_FLAG_FILTERS)[number]["status"];

export const COD_FLAG_NOTE_MAX = 500;

export function parseCodFlagStatus(
  raw: string | string[] | undefined,
): CodFlagFilter {
  const wanted = (Array.isArray(raw) ? raw[0] : raw)?.trim().toUpperCase();
  return COD_FLAG_FILTERS.find((f) => f.status === wanted)?.status ?? "OPEN";
}

export function codFlagsHref(status: CodFlagFilter, cursor = ""): string {
  const q = new URLSearchParams({ status: status.toLowerCase() });
  if (cursor) q.set("cursor", cursor);
  return `/admin/cod-flags?${q.toString()}`;
}

export function codFlagShare(settled: number, delivered: number): string {
  return delivered > 0 ? `${Math.round((settled * 100) / delivered)}%` : "—";
}

export function codFlagNoteError(note: string): string | null {
  const length = [...note.trim()].length;
  if (length === 0) return "Vui lòng nhập ghi chú.";
  return length > COD_FLAG_NOTE_MAX
    ? `Ghi chú tối đa ${COD_FLAG_NOTE_MAX} ký tự.`
    : null;
}
