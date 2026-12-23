import { type Instant, VN_TIME_ZONE } from "@fe-platform/contract/date-time";

export {
  formatDate,
  formatDateTime,
  formatNumericDate,
} from "@fe-platform/contract/date-time";

export function formatTime(at: Instant): string {
  return new Date(at).toLocaleTimeString("vi-VN", {
    timeZone: VN_TIME_ZONE,
    hour: "2-digit",
    minute: "2-digit",
  });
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
