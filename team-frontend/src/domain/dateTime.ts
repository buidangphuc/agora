const VN_TIME_ZONE = "Asia/Ho_Chi_Minh";

type Instant = Date | string | number;

export function formatDateTime(at: Instant): string {
  return new Date(at).toLocaleString("vi-VN", { timeZone: VN_TIME_ZONE });
}

export function formatDate(at: Instant): string {
  return new Date(at).toLocaleDateString("vi-VN", { timeZone: VN_TIME_ZONE });
}

export function formatTime(at: Instant): string {
  return new Date(at).toLocaleTimeString("vi-VN", {
    timeZone: VN_TIME_ZONE,
    hour: "2-digit",
    minute: "2-digit",
  });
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

const dayMonth = new Intl.DateTimeFormat("en-GB", {
  timeZone: VN_TIME_ZONE,
  day: "2-digit",
  month: "2-digit",
});

export function formatDayMonth(at: Instant): string {
  return dayMonth.format(new Date(at));
}

export function endOfVietnamDay(
  year: number,
  month: number,
  day: number,
): number {
  return Date.UTC(year, month - 1, day, 16, 59, 59);
}
