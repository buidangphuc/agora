import {
  WalletEntryStatus,
  WalletTransactionType,
} from "../generated/platform/payment/v1/payment_pb";

const UNKNOWN = "Không xác định";

const TYPE_LABELS: Record<WalletTransactionType, string> = {
  [WalletTransactionType.UNSPECIFIED]: UNKNOWN,
  [WalletTransactionType.ORDER_SETTLEMENT]: "Thanh toán đơn hàng",
  [WalletTransactionType.PAYOUT]: "Rút tiền",
  [WalletTransactionType.REFUND_DEDUCTION]: "Hoàn tiền cho người mua",
  [WalletTransactionType.COMMISSION]: "Phí hoa hồng",
  [WalletTransactionType.COMMISSION_REVERSAL]: "Hoàn phí hoa hồng",
  [WalletTransactionType.SUBSCRIPTION_FEE]: "Phí gói người bán",
  [WalletTransactionType.AD_SPEND]: "Chi phí quảng cáo",
  [WalletTransactionType.PLATFORM_VOUCHER_CLAWBACK]:
    "Thu hồi hỗ trợ mã giảm giá sàn",
  [WalletTransactionType.XU_CLAWBACK]: "Thu hồi phần trả bằng xu",
  [WalletTransactionType.COD_PLATFORM_SHARE]:
    "Agora trả phần xu và mã giảm giá sàn",
  [WalletTransactionType.COD_SHARE_REVERSAL]:
    "Thu hồi phần xu và mã giảm giá sàn của đơn COD",
  [WalletTransactionType.COMPENSATION]: "Agora bù khoản hoàn",
};

const STATUS_LABELS: Record<WalletEntryStatus, string> = {
  [WalletEntryStatus.UNSPECIFIED]: UNKNOWN,
  [WalletEntryStatus.PENDING]: "Đang xử lý",
  [WalletEntryStatus.COMPLETED]: "Hoàn tất",
  [WalletEntryStatus.REJECTED]: "Bị từ chối",
};

export function ledgerTypeLabel(type: WalletTransactionType): string {
  return TYPE_LABELS[type] ?? UNKNOWN;
}

export function ledgerStatusLabel(status: WalletEntryStatus): string {
  return STATUS_LABELS[status] ?? UNKNOWN;
}
