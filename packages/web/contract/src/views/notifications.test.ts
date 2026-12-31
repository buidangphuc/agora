import { describe, expect, it } from "vitest";

import { labelOf } from "./labels";
import { type ViewNoticeParams, noticeText } from "./notifications";

const LANGUAGES = ["vi", "en"] as const;

const CASES: [string, ViewNoticeParams][] = [
  [
    "LISTING_PRICE_DROPPED_SUBSCRIBER",
    { listingId: "l1", amount: "29990000", previousAmount: "31000000" },
  ],
  ["LISTING_BACK_IN_STOCK_SUBSCRIBER", { listingId: "l1" }],
  [
    "LISTING_LOW_STOCK_SELLER",
    { listingId: "l1", listingTitle: "Áo thun", stock: 3 },
  ],
  ["LISTING_APPROVED_SELLER", { listingId: "l1", listingTitle: "Áo thun" }],
  [
    "LISTING_REJECTED_SELLER",
    { listingId: "l1", listingTitle: "Áo thun", moderationReason: "SCAM" },
  ],
  [
    "LISTING_BANNED_SELLER",
    { listingId: "l1", listingTitle: "Áo thun", moderationReason: "SCAM" },
  ],
  [
    "CHAT_MESSAGE_RECIPIENT",
    { senderName: "Shop An", messageExcerpt: "Còn hàng không?" },
  ],
  ["REFERRAL_REWARD_RELEASED_REFERRER", { xu: "10000" }],
  ["ORDER_SHIPPED_BUYER", { trackingCode: "CC1" }],
  ["PARCEL_OUT_FOR_DELIVERY_BUYER", { trackingCode: "CC1" }],
  ["PARCEL_DELIVERED_BUYER", { trackingCode: "CC1" }],
  [
    "PARCEL_DELIVERY_FAILED_BUYER",
    { trackingCode: "CC1", parcelReason: "NO_ANSWER" },
  ],
  ["PARCEL_RETURNING_BUYER", { trackingCode: "CC1" }],
  ["PARCEL_RETURNING_SELLER", { trackingCode: "CC1" }],
  ["ORDER_ENDED_BY_DELIVERY_BUYER", { cancelReason: "PARCEL_LOST" }],
  ["ORDER_ENDED_BY_DELIVERY_SELLER", { cancelReason: "PARCEL_LOST" }],
];

const notice = (code: string, params?: ViewNoticeParams) => ({
  title: "",
  body: "",
  code,
  params,
});

describe("noticeText", () => {
  it.each(LANGUAGES)(
    "writes every code with its parameters in %s",
    (language) => {
      for (const [code, params] of CASES) {
        const text = noticeText(notice(code, params), language);
        expect(text.title, code).not.toBe(
          labelOf("notificationTitle", undefined, language),
        );
        expect(text.body, code).not.toBe(
          labelOf("notificationBody", undefined, language),
        );
        expect(`${text.title} ${text.body}`, code).not.toMatch(/\{|\}/);
      }
    },
  );

  it.each(LANGUAGES)(
    "shows no placeholder when a value is missing in %s",
    (language) => {
      for (const [code, params] of CASES) {
        for (const key of Object.keys(params) as (keyof ViewNoticeParams)[]) {
          const text = noticeText(
            notice(code, { ...params, [key]: undefined }),
            language,
          );
          expect(`${text.title} ${text.body}`, `${code} ${key}`).not.toMatch(
            /\{|\}/,
          );
        }
        const empty = noticeText(notice(code), language);
        expect(`${empty.title} ${empty.body}`, code).not.toMatch(/\{|\}/);
      }
    },
  );

  it("formats price, xu and stock", () => {
    expect(noticeText(notice(...CASES[0])).body).toBe(
      "Sản phẩm bạn theo dõi đã giảm giá còn ₫29.990.000 (trước đó ₫31.000.000).",
    );
    expect(noticeText(notice(...CASES[0]), "en").body).toContain("₫29,990,000");
    expect(noticeText(notice(...CASES[7])).body).toContain("10.000 xu");
    expect(
      noticeText(
        notice("LISTING_LOW_STOCK_SELLER", { listingTitle: "Áo", stock: 0 }),
      ).body,
    ).toBe('Sản phẩm "Áo" chỉ còn 0 trong kho.');
  });

  it("names the shipping brand and the reason of a failed delivery", () => {
    expect(
      noticeText(notice("ORDER_SHIPPED_BUYER", { trackingCode: "CC1" })).body,
    ).toBe(
      "Đơn hàng của bạn đã được giao cho Chuồn Chuồn. Mã vận đơn: CC1.",
    );
    const failed = (parcelReason: string) =>
      noticeText(
        notice("PARCEL_DELIVERY_FAILED_BUYER", {
          trackingCode: "CC1",
          parcelReason,
        }),
      ).body;
    expect(failed("NO_ANSWER")).toBe(
      "Kiện CC1 chưa giao được: Không liên lạc được.",
    );
    expect(failed("UNKNOWN")).toBe("Kiện CC1 chưa giao được: Không xác định.");
  });

  it.each([
    [
      { amount: "50000", xu: "2000" },
      " Bạn được hoàn ₫50.000 và 2.000 xu.",
    ],
    [{ amount: "50000", xu: "0" }, " Bạn được hoàn ₫50.000."],
    [{ xu: "2000" }, " Bạn được hoàn 2.000 xu."],
    [{ amount: "0" }, ""],
    [{}, ""],
  ])("adds the money that goes back for %o", (money, sentence) => {
    expect(
      noticeText(
        notice("ORDER_ENDED_BY_DELIVERY_BUYER", {
          cancelReason: "PARCEL_RETURNED",
          ...money,
        }),
      ).body,
    ).toBe(`Không giao được kiện hàng nên đơn đã bị hủy.${sentence}`);
  });

  it("tells the seller what happens to the stock and no money", () => {
    expect(
      noticeText(
        notice("ORDER_ENDED_BY_DELIVERY_SELLER", {
          cancelReason: "PARCEL_LOST",
          amount: "50000",
        }),
      ).body,
    ).toBe("Kiện hàng bị thất lạc. Tồn kho không được cộng lại.");
  });

  it("keeps the stored texts of a notice without a code", () => {
    const stored = { title: "Đơn mới", body: "Bạn có đơn {mới}" };
    for (const code of ["UNSPECIFIED", undefined]) {
      expect(noticeText({ ...stored, code })).toEqual(stored);
    }
  });

  it("writes the text of an unknown code for a code it does not know", () => {
    expect(noticeText(notice("UNKNOWN", { xu: "1" }))).toEqual({
      title: "Thông báo",
      body: "Nội dung này chưa hiển thị được.",
    });
  });

  it("writes the text of an unknown code for a missing value", () => {
    expect(noticeText(notice("LISTING_APPROVED_SELLER", {}))).toEqual({
      title: "Sản phẩm đã được duyệt",
      body: "Nội dung này chưa hiển thị được.",
    });
  });

  it("reads an unknown or unspecified reason as a value", () => {
    for (const moderationReason of ["UNKNOWN", "UNSPECIFIED"]) {
      expect(
        noticeText(
          notice("LISTING_BANNED_SELLER", {
            listingTitle: "Áo",
            moderationReason,
          }),
        ).body,
      ).toBe('Sản phẩm "Áo" bị khóa: Lý do không xác định.');
    }
  });

  it("fills in one pass and keeps what a person typed", () => {
    expect(
      noticeText(
        notice("LISTING_BANNED_SELLER", {
          listingTitle: "{reason} $& {x",
          moderationReason: "SCAM",
        }),
      ).body,
    ).toBe('Sản phẩm "{reason} $& {x" bị khóa: Lừa đảo.');
  });

  it("writes a chat notice with and without a sender", () => {
    expect(noticeText(notice(...CASES[6]))).toEqual({
      title: "Tin nhắn mới từ Shop An",
      body: "Còn hàng không?",
    });
    expect(
      noticeText(notice("CHAT_MESSAGE_RECIPIENT", { messageExcerpt: "" })),
    ).toEqual({ title: "Tin nhắn mới", body: "" });
    expect(
      noticeText(notice("CHAT_MESSAGE_RECIPIENT", { senderErased: true })),
    ).toEqual({ title: "Tin nhắn mới", body: "Nội dung đã bị xóa" });
  });
});
