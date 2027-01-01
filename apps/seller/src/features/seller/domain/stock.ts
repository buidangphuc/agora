const WINDOW_MS = 30 * 24 * 60 * 60 * 1000;

export function outOfStockText(hours: number): string {
  if (hours > 0 && hours < 1) return "dưới 1 giờ";
  const whole = Math.floor(hours);
  const days = Math.floor(whole / 24);
  const rest = whole % 24;
  if (days === 0) return `${rest} giờ`;
  return rest === 0 ? `${days} ngày` : `${days} ngày ${rest} giờ`;
}

export function knownForWholeWindow(knownSince: string, now: number): boolean {
  return now - Date.parse(knownSince) >= WINDOW_MS;
}

export function coverText(days: number | null): string {
  if (days === null) return "–";
  if (days < 1) return "dưới 1 ngày";
  return `khoảng ${Math.floor(days).toLocaleString("vi-VN")} ngày`;
}
