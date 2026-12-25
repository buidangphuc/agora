import type {
  HeldRewardStatus,
  HoldSignal,
} from "@/lib/gateway/referralRewards";

export const REWARD_NOTE_MAX = 500;

export const REWARD_FILTERS: { status: HeldRewardStatus; label: string }[] = [
  { status: "HELD", label: "Chờ xử lý" },
  { status: "PENDING", label: "Đã duyệt, chờ trả" },
  { status: "RELEASED", label: "Đã trả thưởng" },
  { status: "VOID", label: "Đã hủy" },
];

export const HOLD_SIGNAL_TEXT: Record<HoldSignal, string> = {
  SELF_SHOP: "Đơn mua tại chính shop của người mời",
  SAME_SHOP: "Nhiều người được mời mua đơn đầu tại cùng một shop",
  SIGNUP_BURST: "Nhiều tài khoản được mời đăng ký trong 24 giờ",
  SMALL_ORDER: "Giá trị đơn thấp hơn tiền thưởng",
  UNKNOWN: "Dấu hiệu khác",
};

export function parseRewardStatus(
  raw: string | string[] | undefined,
): HeldRewardStatus {
  const value = Array.isArray(raw) ? raw[0] : raw;
  return REWARD_FILTERS.find((f) => f.status === value)?.status ?? "HELD";
}

export function rewardsHref(status: HeldRewardStatus, cursor = ""): string {
  const query = new URLSearchParams({ tab: "referral", status });
  if (cursor) query.set("cursor", cursor);
  return `/admin/cases?${query}`;
}

export function rewardNoteError(note: string): string | undefined {
  const length = note.trim().length;
  if (length === 0) return "Vui lòng nhập ghi chú.";
  if (length > REWARD_NOTE_MAX) return "Ghi chú tối đa 500 ký tự.";
}
