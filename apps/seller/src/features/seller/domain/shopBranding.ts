import { FIELD_LIMITS } from "@fe-platform/contract/field-limits";

export const TAGLINE_MAX = FIELD_LIMITS["shop.tagline"].max;
export const THEMES: readonly string[] = ["default", "dark", "festive"];

function isControl(ch: string): boolean {
  const c = ch.codePointAt(0) ?? 0;
  return c <= 0x1f || (c >= 0x7f && c <= 0x9f);
}

export function validateTagline(value: string): string | null {
  const v = value.trim();
  if ([...v].some(isControl)) {
    return "Tagline không được chứa ký tự điều khiển.";
  }
  if ([...v].length > TAGLINE_MAX)
    return `Tagline tối đa ${TAGLINE_MAX} ký tự.`;
  return null;
}
export function validateTheme(value: string): string | null {
  return THEMES.includes(value) ? null : "Giao diện không hợp lệ.";
}
export function addFeatured(
  ids: string[],
  id: string,
  limit: number | null = null,
): { ok: true; ids: string[] } | { ok: false; error: string } {
  if (ids.includes(id)) return { ok: true, ids: [...ids] };
  if (limit !== null && ids.length >= limit) {
    return { ok: false, error: `Tối đa ${limit} sản phẩm nổi bật.` };
  }
  return { ok: true, ids: [...ids, id] };
}
export function moveFeatured(
  ids: string[],
  index: number,
  delta: number,
): string[] {
  const to = index + delta;
  if (index < 0 || index >= ids.length || to < 0 || to >= ids.length) {
    return [...ids];
  }
  const out = [...ids];
  [out[index], out[to]] = [out[to], out[index]];
  return out;
}
