export {
  formatDateTime,
  formatNumericDate,
  parseVnDateTimeLocal,
  toVnDateTimeLocal,
} from "@fe-platform/contract/date-time";

export const VN_OFFSET_MS = 7 * 60 * 60 * 1000;

function wallClock(at: string): string | null {
  const t = new Date(at).getTime();
  return Number.isNaN(t)
    ? null
    : new Date(t + VN_OFFSET_MS).toISOString().slice(0, 19);
}

export function formatVnSeconds(iso: string): string {
  if (!iso) return "";
  return wallClock(iso)?.replace("T", " ") ?? iso;
}

export function formatVnMinutes(iso: string): string {
  if (!iso) return "";
  return wallClock(iso)?.slice(0, 16).replace("T", " ") ?? iso;
}

export function formatVnClock(iso: string): string | null {
  return wallClock(iso)?.slice(11) ?? null;
}

export function formatVnDayFirst(iso: string): string | null {
  const wall = wallClock(iso);
  if (!wall) return null;
  const [year, month, day] = wall.slice(0, 10).split("-");
  return `${day}/${month}/${year} ${wall.slice(11, 16)}`;
}

const campaignTime = new Intl.DateTimeFormat("vi-VN", {
  timeZone: "Asia/Ho_Chi_Minh",
  year: "numeric",
  month: "2-digit",
  day: "2-digit",
  hour: "2-digit",
  minute: "2-digit",
  hour12: false,
});

export function formatVnCampaignTime(iso: string): string | null {
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? null : campaignTime.format(d);
}
