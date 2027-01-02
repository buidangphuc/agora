import { proto3 } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";

import { VoucherRefusal } from "../generated/platform/promotion/v1/voucher_refusal_pb";
import { voucherRefusalText } from "./voucher-refusals";

const TEXTS = {
  CODE_REQUIRED: "Vui lòng nhập mã giảm giá.",
  CODE_NOT_FOUND: "Không tìm thấy mã giảm giá.",
  INACTIVE: "Mã giảm giá đã ngừng áp dụng.",
  NOT_STARTED: "Mã giảm giá chưa đến thời gian áp dụng.",
  EXPIRED: "Mã giảm giá đã hết hạn.",
  BELOW_MIN_SPEND: "Đơn hàng chưa đạt giá trị tối thiểu của mã giảm giá.",
  WRONG_SELLER: "Mã giảm giá không áp dụng cho shop này.",
  QUOTA_EXHAUSTED: "Mã giảm giá đã hết lượt sử dụng.",
  NOT_ELIGIBLE: "Bạn không đủ điều kiện dùng mã giảm giá này.",
  PER_USER_LIMIT: "Bạn đã dùng hết số lượt của mã giảm giá này.",
  RESERVATION_RELEASED:
    "Lượt giữ mã giảm giá đã hết hiệu lực. Vui lòng áp dụng lại.",
  UNAVAILABLE: "Không kiểm tra được mã giảm giá. Vui lòng thử lại.",
  NOT_IN_CHECKOUT: "Mã giảm giá không áp dụng cho đơn hàng này.",
  WRONG_SLOT: "Mã giảm giá không dùng được ở ô này.",
};

describe("voucherRefusalText", () => {
  it("has its own Vietnamese text for every refusal of the contract", () => {
    const shown = proto3
      .getEnumType(VoucherRefusal)
      .values.filter((v) => v.no !== 0)
      .map((v) => [v.localName, voucherRefusalText(v.no)]);
    expect(Object.fromEntries(shown)).toEqual(TEXTS);
  });

  it("names the minimum spend when the quote sends it", () => {
    expect(
      voucherRefusalText(VoucherRefusal.BELOW_MIN_SPEND, "vi", 200000),
    ).toBe(
      "Đơn hàng chưa đạt giá trị tối thiểu 200.000đ của mã giảm giá.",
    );
    expect(voucherRefusalText(VoucherRefusal.EXPIRED, "vi", 200000)).toBe(
      TEXTS.EXPIRED,
    );
  });

  it("shows the generic text for a refusal that this build does not know", () => {
    expect(voucherRefusalText(99 as VoucherRefusal)).toBe(
      "Mã giảm giá không hợp lệ.",
    );
    expect(voucherRefusalText(VoucherRefusal.UNSPECIFIED)).toBe(
      "Mã giảm giá không hợp lệ.",
    );
  });
});
