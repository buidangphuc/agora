export const VN_TIME_ZONE = "Asia/Ho_Chi_Minh";

export type Instant = Date | string | number;

export function formatDateTime(at: Instant): string {
  return new Date(at).toLocaleString("vi-VN", { timeZone: VN_TIME_ZONE });
}

export function formatDate(at: Instant): string {
  return new Date(at).toLocaleDateString("vi-VN", { timeZone: VN_TIME_ZONE });
}

const numericDate = new Intl.DateTimeFormat("en-GB", {
  timeZone: VN_TIME_ZONE,
  day: "2-digit",
  month: "2-digit",
  year: "numeric",
});

export function formatNumericDate(at: Instant): string {
  return numericDate.format(new Date(at));
}

const DATETIME_LOCAL = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$/;
const VN_OFFSET_MS = 7 * 60 * 60 * 1000;

export function parseVnDateTimeLocal(raw: string): Date | null {
  if (!DATETIME_LOCAL.test(raw)) return null;
  const at = new Date(`${raw}:00+07:00`);
  return Number.isNaN(at.getTime()) ? null : at;
}

export function toVnDateTimeLocal(at: Instant): string {
  const t = new Date(at).getTime();
  return Number.isNaN(t)
    ? ""
    : new Date(t + VN_OFFSET_MS).toISOString().slice(0, 16);
}
