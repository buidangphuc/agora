import { proto3 } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";

import { CancelReason } from "../generated/platform/order/v1/order_pb";
import {
  BUYER_CANCEL_TEXT,
  SELLER_CANCEL_TEXT,
  buyerCancelNote,
  buyerCancelText,
  sellerCancelNote,
  sellerCancelText,
} from "./cancelReasons";
import { labelOf } from "./labels";

const LANGS = ["vi", "en"] as const;
const REASONS = proto3.getEnumType(CancelReason).values.map((v) => v.no);
const PARCEL = [
  [CancelReason.PARCEL_RETURNED, "PARCEL_RETURNED"],
  [CancelReason.PARCEL_LOST, "PARCEL_LOST"],
  [CancelReason.PARCEL_DAMAGED, "PARCEL_DAMAGED"],
  [CancelReason.PICKUP_FAILED, "PICKUP_FAILED"],
] as const;
const STOCK_BACK = /Tồn kho (sản phẩm )?(được cộng lại|đã được hoàn lại)/;

describe("cancel reason words", () => {
  it.each(LANGS)("has words for every reason in %s", (lang) => {
    for (const reason of REASONS) {
      expect(buyerCancelText(reason, lang)).toBeTruthy();
      expect(sellerCancelText(reason, lang)).toBeTruthy();
    }
    expect(Object.keys(BUYER_CANCEL_TEXT[lang])).toHaveLength(REASONS.length);
    expect(Object.keys(SELLER_CANCEL_TEXT[lang])).toHaveLength(REASONS.length);
    expect(buyerCancelText(99, lang)).toBe(
      buyerCancelText(CancelReason.UNSPECIFIED, lang),
    );
    expect(sellerCancelText(99, lang)).toBe(
      sellerCancelText(CancelReason.UNSPECIFIED, lang),
    );
  });

  it("a lost or damaged parcel does not say that stock went back", () => {
    for (const cancelReason of [
      CancelReason.PARCEL_LOST,
      CancelReason.PARCEL_DAMAGED,
    ]) {
      expect(buyerCancelNote({ cancelReason })).not.toMatch(STOCK_BACK);
      expect(sellerCancelNote({ cancelReason })).not.toMatch(STOCK_BACK);
      expect(sellerCancelText(cancelReason, "en")).toContain("not added back");
    }
    for (const cancelReason of [
      CancelReason.PARCEL_RETURNED,
      CancelReason.PICKUP_FAILED,
    ]) {
      expect(sellerCancelNote({ cancelReason })).toContain(
        "Tồn kho được cộng lại",
      );
    }
    for (const cancelReason of [
      CancelReason.UNSPECIFIED,
      CancelReason.ADMIN_FORCE_FAIL,
    ]) {
      expect(buyerCancelNote({ cancelReason })).not.toMatch(STOCK_BACK);
      expect(sellerCancelNote({ cancelReason })).not.toMatch(STOCK_BACK);
    }
  });

  it.each(LANGS)("a parcel reason reads as its notice in %s", (lang) => {
    for (const [reason, code] of PARCEL) {
      expect(buyerCancelText(reason, lang)).toBe(
        labelOf("deliveryEndBuyer", code, lang),
      );
      expect(sellerCancelText(reason, lang)).toBe(
        labelOf("deliveryEndSeller", code, lang),
      );
    }
  });

  it("names no money for any order", () => {
    const paid = { paidAt: "2026-10-01T00:00:00.000Z", totalAmount: 1000 };
    const orders = [
      { ...paid, xuAmount: 0 },
      { paidAt: "", totalAmount: 1000, xuAmount: 0 },
      { paidAt: "", totalAmount: 1000, xuAmount: 5 },
      { ...paid, xuAmount: 5 },
      { ...paid, xuAmount: 500, directRefundedAmount: 400 },
    ];
    for (const [cancelReason] of PARCEL) {
      for (const order of orders) {
        expect(buyerCancelNote({ ...order, cancelReason })).toBe(
          buyerCancelText(cancelReason, "vi"),
        );
      }
      expect(sellerCancelNote({ cancelReason })).toBe(
        sellerCancelText(cancelReason, "vi"),
      );
    }
    expect(
      buyerCancelNote({ cancelReason: CancelReason.SELLER_UNAVAILABLE }),
    ).toBe("Người bán không thể giao đơn hàng này nên hệ thống đã hủy đơn.");
  });
});
