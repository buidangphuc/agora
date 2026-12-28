import {
  ModerationReason,
  type ScreenFlag,
  ScreenFlagSource,
} from "../generated/platform/listing/v1/listing_pb";

const REASON_TEXTS: Record<ModerationReason, string> = {
  [ModerationReason.UNSPECIFIED]: "Lý do không xác định",
  [ModerationReason.PROHIBITED_ITEM]: "Hàng cấm",
  [ModerationReason.COUNTERFEIT]: "Hàng giả",
  [ModerationReason.SCAM]: "Lừa đảo",
  [ModerationReason.MISLEADING]: "Thông tin gây hiểu lầm",
  [ModerationReason.INAPPROPRIATE]: "Nội dung không phù hợp",
  [ModerationReason.DUPLICATE]: "Tin đăng trùng lặp",
  [ModerationReason.SELLER_ENFORCEMENT]: "Tài khoản người bán bị hạn chế",
  [ModerationReason.OTHER]: "Khác",
  [ModerationReason.SHOP_NOT_ACTIVE]: "Cửa hàng không hoạt động",
};

export const DECISION_REASONS: readonly ModerationReason[] = [
  ModerationReason.PROHIBITED_ITEM,
  ModerationReason.COUNTERFEIT,
  ModerationReason.SCAM,
  ModerationReason.MISLEADING,
  ModerationReason.INAPPROPRIATE,
  ModerationReason.DUPLICATE,
  ModerationReason.OTHER,
];

export const REPORT_REASONS: readonly ModerationReason[] =
  DECISION_REASONS.filter((reason) => reason !== ModerationReason.DUPLICATE);

export function moderationReasonText(reason: ModerationReason): string {
  return REASON_TEXTS[reason] ?? REASON_TEXTS[ModerationReason.UNSPECIFIED];
}

const FLAG_TEXTS: Record<ScreenFlagSource, (flag: ScreenFlag) => string> = {
  [ScreenFlagSource.UNSPECIFIED]: () => "Cờ không xác định",
  [ScreenFlagSource.KEYWORD]: (flag) => `Từ khóa: ${flag.keyword}`,
  [ScreenFlagSource.AI]: (flag) => `AI: ${moderationReasonText(flag.reason)}`,
  [ScreenFlagSource.AI_UNREADABLE]: () => "AI: không đọc được kết quả kiểm tra",
};

export function screenFlagText(flag: ScreenFlag): string {
  const text =
    FLAG_TEXTS[flag.source] ?? FLAG_TEXTS[ScreenFlagSource.UNSPECIFIED];
  return text(flag);
}
