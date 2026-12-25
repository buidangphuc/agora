import { VoucherRefusal } from "../generated/platform/promotion/v1/voucher_refusal_pb";

const TEXTS: Record<VoucherRefusal, string> = {
  [VoucherRefusal.UNSPECIFIED]: "Mã giảm giá không hợp lệ.",
  [VoucherRefusal.CODE_REQUIRED]: "Vui lòng nhập mã giảm giá.",
  [VoucherRefusal.CODE_NOT_FOUND]: "Không tìm thấy mã giảm giá.",
  [VoucherRefusal.INACTIVE]: "Mã giảm giá đã ngừng áp dụng.",
  [VoucherRefusal.NOT_STARTED]: "Mã giảm giá chưa đến thời gian áp dụng.",
  [VoucherRefusal.EXPIRED]: "Mã giảm giá đã hết hạn.",
  [VoucherRefusal.BELOW_MIN_SPEND]:
    "Đơn hàng chưa đạt giá trị tối thiểu của mã giảm giá.",
  [VoucherRefusal.WRONG_SELLER]: "Mã giảm giá không áp dụng cho shop này.",
  [VoucherRefusal.QUOTA_EXHAUSTED]: "Mã giảm giá đã hết lượt sử dụng.",
  [VoucherRefusal.NOT_ELIGIBLE]: "Bạn không đủ điều kiện dùng mã giảm giá này.",
  [VoucherRefusal.PER_USER_LIMIT]:
    "Bạn đã dùng hết số lượt của mã giảm giá này.",
  [VoucherRefusal.RESERVATION_RELEASED]:
    "Lượt giữ mã giảm giá đã hết hiệu lực. Vui lòng áp dụng lại.",
  [VoucherRefusal.UNAVAILABLE]:
    "Không kiểm tra được mã giảm giá. Vui lòng thử lại.",
  [VoucherRefusal.NOT_IN_CHECKOUT]:
    "Mã giảm giá không áp dụng cho đơn hàng này.",
  [VoucherRefusal.WRONG_SLOT]: "Mã giảm giá không dùng được ở ô này.",
};

export function voucherRefusalText(refusal: VoucherRefusal): string {
  return TEXTS[refusal] ?? TEXTS[VoucherRefusal.UNSPECIFIED];
}
