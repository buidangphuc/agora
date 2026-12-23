import { formatDayMonth } from "@/domain/dateTime";

export function formatDeliveryDate(
  iso: string | null | undefined,
): string | null {
  if (!iso) return null;
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return null;
  return formatDayMonth(d);
}
