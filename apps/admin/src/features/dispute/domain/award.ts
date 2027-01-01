import { formatMoney } from "@fe-platform/contract/views/money";

const WHOLE_NUMBER = /^\d+$/;

export function parseAward(text: string, limit: number): number | null {
  const trimmed = text.trim();
  if (!WHOLE_NUMBER.test(trimmed)) return null;
  const value = Number(trimmed);
  return value >= 1 && value <= limit ? value : null;
}

export function isWholeAward(
  awarded: number,
  { awardLimit, awardFixed }: { awardLimit: number; awardFixed: boolean },
): boolean {
  return !awardFixed && awarded === awardLimit;
}

export function awardError(limit: number, fixed = false): string {
  return fixed
    ? `Khoản tiền mặt này chỉ xử được trọn ${formatMoney(limit)}.`
    : `Số tiền phải từ 1đ đến ${formatMoney(limit)}.`;
}
