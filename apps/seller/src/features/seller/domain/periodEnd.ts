import { formatNumericDate } from "@/domain/dateTime";

export function formatPeriodEnd(iso: string): string {
  return Number.isNaN(Date.parse(iso)) ? iso : formatNumericDate(iso);
}
