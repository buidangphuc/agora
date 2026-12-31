import type { HeldRewardStatus } from "@/lib/gateway/referralRewards";
import { labelOf } from "@fe-platform/contract/views/labels";

export const REWARD_NOTE_MAX = 500;

export const REWARD_FILTERS: { status: HeldRewardStatus; label: string }[] = (
  ["HELD", "PENDING", "RELEASED", "VOID"] as const
).map((status) => ({
  status,
  label: labelOf("referralRewardStatus", status),
}));

export function parseRewardStatus(
  raw: string | string[] | undefined,
): HeldRewardStatus {
  const value = Array.isArray(raw) ? raw[0] : raw;
  return REWARD_FILTERS.find((f) => f.status === value)?.status ?? "HELD";
}

export function rewardsHref(status: HeldRewardStatus, cursor = ""): string {
  const query = new URLSearchParams({ status });
  if (cursor) query.set("cursor", cursor);
  return `/admin/referrals?${query}`;
}

export function rewardNoteError(note: string): string | undefined {
  const length = note.trim().length;
  if (length === 0) return "Vui lòng nhập ghi chú.";
  if (length > REWARD_NOTE_MAX) return "Ghi chú tối đa 500 ký tự.";
}
