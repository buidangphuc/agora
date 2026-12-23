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
