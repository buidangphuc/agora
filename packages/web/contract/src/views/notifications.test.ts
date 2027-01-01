import { afterEach, describe, expect, it } from "vitest";

import type { ModerationReason } from "../generated/platform/listing/v1/listing_pb";
import type { ParcelReason } from "../generated/platform/logistics/v1/logistics_pb";
import {
  Notification,
  NotificationAudience,
  NotificationCode,
  NotificationParams,
  NotificationType,
} from "../generated/platform/notification/v1/notification_pb";
import {
  type CancelReason,
  ReturnReason,
  ReturnRejectReason,
  UndoKind,
  type UndoMoneyState,
} from "../generated/platform/order/v1/order_pb";
import {
  type AdjustmentReason,
  PaymentMethod,
  type PayoutFailure,
  type PayoutRejectReason,
  type SellerDebtCause,
  type UnmatchedMoneyReason,
} from "../generated/platform/payment/v1/payment_pb";
import { labelOf } from "./labels";
import {
  type ViewNoticeParams,
  mapNotification,
  noticeText,
} from "./notifications";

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
];

const DEADLINE = "2026-11-02T17:00:00.000Z";
const ORDER = { orderId: "o1" };

type MoneyCase = [string, ViewNoticeParams, (keyof ViewNoticeParams)[]];

const MONEY_CASES: MoneyCase[] = [
  [
    "ORDER_PLACED_SELLER",
    { ...ORDER, amount: "1000", deadline: DEADLINE },
    ["deadline"],
  ],
  [
    "ORDER_PAYMENT_DUE_BUYER",
    { ...ORDER, amount: "1000", deadline: DEADLINE },
    ["deadline"],
  ],
  ["ORDER_SHIP_OVERDUE_SELLER", { ...ORDER, deadline: DEADLINE }, ["deadline"]],
  ["ORDER_COMPLETED_BUYER", { ...ORDER, deadline: DEADLINE }, ["deadline"]],
  [
    "RETURN_REQUESTED_SELLER",
    { ...ORDER, amount: "1000", units: 2, deadline: DEADLINE },
    ["units", "deadline"],
  ],
  [
    "ORDER_ENDED_BY_DELIVERY_BUYER",
    { ...ORDER, cancelReason: "PARCEL_LOST", amount: "1000", xu: "7" },
    ["amount", "xu"],
  ],
  [
    "ORDER_ENDED_BY_DELIVERY_SELLER",
    { ...ORDER, cancelReason: "PARCEL_LOST" },
    [],
  ],
  [
    "ORDER_CANCELLED_UNPAID_BUYER",
    { ...ORDER, cancelReason: "CHANGED_MIND", xu: "7" },
    ["xu"],
  ],
  [
    "ORDER_CANCELLED_REFUND_BUYER",
    { ...ORDER, cancelReason: "CHANGED_MIND", amount: "1000", xu: "7" },
    ["amount", "xu"],
  ],
  ["ORDER_CANCELLED_SELLER", { ...ORDER, cancelReason: "CHANGED_MIND" }, []],
  [
    "REFUND_SCHEDULED_BUYER",
    { ...ORDER, amount: "1000", xu: "7", deadline: DEADLINE },
    ["amount", "xu", "deadline"],
  ],
  [
    "REFUND_SCHEDULED_SELLER",
    { ...ORDER, amount: "1000", deadline: DEADLINE },
    ["deadline"],
  ],
  [
    "RETURN_REJECTED_BUYER",
    { ...ORDER, rejectReason: "GOODS_USED", deadline: DEADLINE },
    ["deadline"],
  ],
  [
    "REFUND_DECIDED_BUYER",
    { ...ORDER, amount: "1000", xu: "7" },
    ["amount", "xu"],
  ],
  [
    "REFUND_DECIDED_SELLER",
    {
      ...ORDER,
      amount: "1000",
      undoKind: "RETURN",
      returnReason: "DAMAGED",
      units: 2,
    },
    ["units"],
  ],
  [
    "SELLER_OWES_CASH_BUYER",
    { ...ORDER, amount: "1000", xu: "7", deadline: DEADLINE },
    ["xu", "deadline"],
  ],
  [
    "SELLER_OWES_CASH_SELLER",
    { ...ORDER, amount: "1000", units: 2 },
    ["units"],
  ],
  [
    "SELLER_SAYS_PAID_BUYER",
    { ...ORDER, amount: "1000", deadline: DEADLINE },
    ["deadline"],
  ],
  ["REFUND_DELAYED_BUYER", { ...ORDER }, []],
  [
    "REFUND_ARRIVED_BUYER",
    { ...ORDER, amount: "1000", paymentMethod: "MOCK_MOMO" },
    [],
  ],
  ["LATE_MONEY_BUYER", { ...ORDER, amount: "1000" }, ["amount"]],
  ["CASH_CLOSED_BUYER", { ...ORDER, amount: "1000" }, []],
  ["CASH_CLOSED_SELLER", { ...ORDER, amount: "1000" }, []],
  [
    "ORDER_CANCELLED_ALREADY_REFUNDED_BUYER",
    { ...ORDER, cancelReason: "CHANGED_MIND" },
    [],
  ],
  ["REFUND_PAID_BY_HAND_BUYER", { ...ORDER, amount: "1000" }, []],
  [
    "ORDER_CANCELLED_BEFORE_PAYMENT_BUYER",
    { ...ORDER, cancelReason: "CHANGED_MIND", xu: "7" },
    ["xu"],
  ],
  ["PAYOUT_APPROVED_SELLER", { amount: "1000" }, []],
  ["PAYOUT_PAID_SELLER", { amount: "1000" }, []],
  [
    "PAYOUT_FAILED_SELLER",
    { amount: "1000", payoutFailure: "ACCOUNT_CLOSED" },
    [],
  ],
  [
    "PAYOUT_REJECTED_SELLER",
    { amount: "1000", payoutRejectReason: "NOT_COVERED" },
    [],
  ],
  ["MONEY_RELEASED_SELLER", { ...ORDER, amount: "1000" }, []],
  [
    "DEBT_OPENED_SELLER",
    { ...ORDER, amount: "1000", debtCause: "REFUND" },
    ["orderId"],
  ],
  [
    "DEBT_CLOSED_SELLER",
    { amount: "1000", adjustmentReason: "WRONG_BOOKING" },
    ["adjustmentReason"],
  ],
  [
    "WALLET_CREDITED_SELLER",
    { ...ORDER, amount: "1000", adjustmentReason: "WRONG_BOOKING" },
    ["orderId"],
  ],
  [
    "WALLET_DEBITED_SELLER",
    { ...ORDER, amount: "1000", adjustmentReason: "WRONG_BOOKING" },
    ["orderId"],
  ],
  [
    "UNMATCHED_MONEY_BUYER",
    { ...ORDER, amount: "1000", unmatchedReason: "WRONG_AMOUNT" },
    ["orderId"],
  ],
  [
    "UNMATCHED_MONEY_ARRIVED_BUYER",
    { ...ORDER, amount: "1000", paymentMethod: "MOCK_BANK" },
    ["orderId"],
  ],
  ["UNMATCHED_MONEY_BY_HAND_BUYER", { ...ORDER, amount: "1000" }, ["orderId"]],
  ["UNMATCHED_MONEY_DELAYED_BUYER", { ...ORDER, amount: "1000" }, ["orderId"]],
  [
    "REFUND_REQUESTED_SELLER",
    {
      ...ORDER,
      amount: "1000",
      undoKind: "RETURN",
      returnReason: "DAMAGED",
      deadline: DEADLINE,
    },
    ["deadline"],
  ],
  ["REFUND_NOTHING_DUE_BUYER", { ...ORDER }, []],
  [
    "DISPUTE_OPENED_SELLER",
    { ...ORDER, amount: "1000", orderMoneyHeld: true },
    ["amount", "orderMoneyHeld"],
  ],
  [
    "RULED_REFUND_BUYER",
    { ...ORDER, amount: "1000", xu: "7" },
    ["amount", "xu"],
  ],
  ["RULED_REFUND_SELLER", { ...ORDER, amount: "1000" }, []],
  ["SELLER_OWES_RULED_BUYER", { ...ORDER, amount: "1000", xu: "7" }, ["xu"]],
  ["SELLER_OWES_RULED_SELLER", { ...ORDER, amount: "1000" }, []],
  [
    "DISPUTE_NOT_UPHELD_BUYER",
    {
      ...ORDER,
      amount: "1000",
      cashState: "SELLER_SAYS_PAID",
      deadline: DEADLINE,
    },
    ["amount", "cashState", "deadline"],
  ],
  [
    "DISPUTE_NOT_UPHELD_SELLER",
    { ...ORDER, amount: "1000", cashState: "SELLER_OWES" },
    ["amount", "cashState"],
  ],
  ["DISPUTE_ENDED_BY_BUYER_SELLER", { ...ORDER, amount: "1000" }, []],
];

const NOTHING_WITHOUT_AMOUNT = [
  "REFUND_SCHEDULED_SELLER",
  "REFUND_DECIDED_SELLER",
];

const ONE_OF_AMOUNT_AND_XU = [
  "ORDER_CANCELLED_REFUND_BUYER",
  "REFUND_SCHEDULED_BUYER",
  "REFUND_DECIDED_BUYER",
  "RULED_REFUND_BUYER",
];

const ARRIVAL =
  /đã về|đã hoàn xong|\barrived\b|\breached\b|refunded .*in full/i;

const notice = (code: string, params?: ViewNoticeParams) => ({
  code,
  params,
});

describe("noticeText", () => {
  it.each(LANGUAGES)(
    "writes every code with its parameters in %s",
    (language) => {
      for (const [code, params] of [...CASES, ...MONEY_CASES]) {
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
      const unknown = labelOf("notificationBody", undefined, language);
      for (const [code, params, optional] of MONEY_CASES) {
        const required = (
          Object.keys(params) as (keyof ViewNoticeParams)[]
        ).filter(
          (key) =>
            !optional.includes(key) &&
            key !== "orderId" &&
            !(key === "amount" && NOTHING_WITHOUT_AMOUNT.includes(code)),
        );
        for (const key of required) {
          const text = noticeText(
            notice(code, { ...params, [key]: undefined }),
            language,
          );
          expect(text.body, `${code} ${key}`).toBe(unknown);
        }
      }
      expect(
        noticeText(
          notice("MONEY_RELEASED_SELLER", { amount: "1000" }),
          language,
        ).body,
      ).toBe(unknown);
      for (const [code, params] of MONEY_CASES) {
        const without = { ...params, amount: undefined, xu: undefined };
        const zero = { ...params, amount: "0", xu: "0" };
        if (NOTHING_WITHOUT_AMOUNT.includes(code)) {
          expect(noticeText(notice(code, without), language), code).toEqual(
            noticeText(notice(code, zero), language),
          );
        }
        if (
          NOTHING_WITHOUT_AMOUNT.includes(code) ||
          code === "RETURN_REQUESTED_SELLER"
        ) {
          const text = noticeText(notice(code, zero), language).body;
          expect(text, code).not.toBe(unknown);
          expect(text, code).not.toMatch(/(^|[^\d.,])0(đ| xu)|\{|\}/);
        }
      }
      for (const [code, params] of MONEY_CASES.filter(([c]) =>
        ONE_OF_AMOUNT_AND_XU.includes(c),
      )) {
        const none = noticeText(
          notice(code, { ...params, amount: undefined, xu: undefined }),
          language,
        );
        expect(none.body, code).toBe(unknown);
      }
    },
  );

  it.each(LANGUAGES)("leaves out an optional phrase in %s", (language) => {
    const unknown = labelOf("notificationBody", undefined, language);
    for (const [code, params, optional] of MONEY_CASES) {
      const full = noticeText(notice(code, params), language).body;
      for (const key of optional) {
        const text = noticeText(
          notice(code, { ...params, [key]: undefined }),
          language,
        ).body;
        expect(text, `${code} ${key}`).not.toBe(unknown);
        expect(text, `${code} ${key}`).not.toMatch(/\{|\}| {2}| [.,:]/);
        expect(text.length, `${code} ${key}`).toBeLessThan(full.length);
      }
    }
  });

  it("formats price, xu and stock", () => {
    expect(noticeText(notice(...CASES[0])).body).toBe(
      "Sản phẩm bạn theo dõi đã giảm giá còn 29.990.000đ (trước đó 31.000.000đ).",
    );
    expect(noticeText(notice(...CASES[0]), "en").body).toContain("29,990,000đ");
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
    ).toBe("Đơn hàng của bạn đã được giao cho Chuồn Chuồn. Mã vận đơn: CC1.");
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
    [{ amount: "50000", xu: "2000" }, " Bạn sẽ được hoàn 50.000đ và 2.000 xu."],
    [{ amount: "50000", xu: "0" }, " Bạn sẽ được hoàn 50.000đ."],
    [{ xu: "2000" }, " Bạn sẽ được hoàn 2.000 xu."],
    [{ amount: "0" }, ""],
    [{}, ""],
  ])("adds what will be given back for %o", (money, sentence) => {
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

  it("writes the text of the unset code for a notice without a code", () => {
    for (const code of ["UNSPECIFIED", undefined]) {
      expect(noticeText({ code })).toEqual({
        title: "Thông báo",
        body: "Nội dung này chưa hiển thị được.",
      });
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

  const body = (code: string, params: ViewNoticeParams) =>
    noticeText(notice(code, params)).body;

  it("an unpaid cancel names only the xu", () => {
    const params = { ...ORDER, cancelReason: "CHANGED_MIND", xu: "5000" };
    const cash = body("ORDER_CANCELLED_UNPAID_BUYER", params);
    expect(cash).toContain("Bạn chưa bị thu tiền.");
    const online = body("ORDER_CANCELLED_BEFORE_PAYMENT_BUYER", params);
    expect(online).toContain("Agora chưa nhận được thanh toán.");
    expect(online).not.toContain("chưa bị thu");
    for (const text of [cash, online]) {
      expect(text).toContain("5.000 xu");
      expect(text).not.toMatch(/\d[\d.]*đ/);
    }
  });

  it("a cancel after a full refund does not deny the payment", () => {
    const text = body("ORDER_CANCELLED_ALREADY_REFUNDED_BUYER", {
      ...ORDER,
      cancelReason: "CHANGED_MIND",
      amount: "1000",
    });
    expect(text).toContain("đã được chấp nhận hoàn trước đó");
    expect(text).not.toMatch(/chưa bị thu|chưa nhận được|\d[\d.]*đ/);
    expect(text).not.toMatch(ARRIVAL);
  });

  it("names an order by the first eight characters, as the pages do", () => {
    const params = {
      orderId: "2ba7a175-acf9-476d-8fa9-0d333e95850a",
      amount: "1000",
    };
    expect(body("RETURN_REQUESTED_SELLER", params)).toBe(
      `Đơn #${params.orderId.slice(0, 8)} có yêu cầu trả hàng, hoàn 1.000đ. Hãy trả lời.`,
    );
  });

  it("money paid by hand names no payment method", () => {
    const params = { ...ORDER, amount: "75290", paymentMethod: "MOCK_MOMO" };
    expect(body("REFUND_ARRIVED_BUYER", params)).toBe(
      "Đơn #o1: 75.290đ đã về ví điện tử của bạn.",
    );
    expect(body("REFUND_PAID_BY_HAND_BUYER", params)).toBe(
      "Đơn #o1: Agora đã chuyển khoản 75.290đ cho bạn.",
    );
  });

  it.each([
    [
      "PAYOUT_FAILED_SELLER",
      { amount: "5000", payoutFailure: "ACCOUNT_CLOSED" },
      "Khoản rút 5.000đ đã trở lại ví của bạn: tài khoản nhận tiền đã đóng.",
      "The payout of 5,000đ is back in your wallet: the account is closed.",
    ],
    [
      "PAYOUT_REJECTED_SELLER",
      { amount: "5000", payoutRejectReason: "NOT_COVERED" },
      "Khoản rút 5.000đ đã trở lại ví của bạn: số dư có thể rút không đủ, vì tiền đã hoàn hoặc đang bị giữ.",
      "The payout of 5,000đ is back in your wallet: the money that can be paid out does not cover it, because it was refunded or is on hold.",
    ],
    [
      "DEBT_OPENED_SELLER",
      { ...ORDER, amount: "5000", debtCause: "REFUND" },
      "Ví đang âm 5.000đ: khoản hoàn cho người mua của đơn #o1. Tiền bán hàng tiếp theo sẽ bù vào khoản này.",
      "Your wallet is 5,000đ below zero: a refund to the buyer of order #o1. Your next sales will cover it.",
    ],
    [
      "DEBT_OPENED_SELLER",
      { amount: "5000", debtCause: "REFUND" },
      "Ví đang âm 5.000đ: khoản hoàn cho người mua. Tiền bán hàng tiếp theo sẽ bù vào khoản này.",
      "Your wallet is 5,000đ below zero: a refund to the buyer. Your next sales will cover it.",
    ],
    [
      "DEBT_CLOSED_SELLER",
      { amount: "5000", adjustmentReason: "WRONG_BOOKING" },
      "Khoản âm trong ví, có lúc đến 5.000đ, đã được bù đủ. Lý do: Agora sửa một bút toán sai.",
      "The debt in your wallet, 5,000đ at its highest, is covered. Reason: Agora corrected a wrong booking.",
    ],
    [
      "DEBT_CLOSED_SELLER",
      { amount: "5000" },
      "Khoản âm trong ví, có lúc đến 5.000đ, đã được bù đủ.",
      "The debt in your wallet, 5,000đ at its highest, is covered.",
    ],
  ])("writes the whole body of %s for %o", (code, params, vi, en) => {
    expect(body(code, params)).toBe(vi);
    expect(noticeText(notice(code, params), "en").body).toBe(en);
  });

  it("reads an empty order id as no order", () => {
    const debt = { orderId: "", amount: "5000", debtCause: "REFUND" };
    expect(body("DEBT_OPENED_SELLER", debt)).toBe(
      body("DEBT_OPENED_SELLER", { ...debt, orderId: undefined }),
    );
    expect(body("MONEY_RELEASED_SELLER", { orderId: "", amount: "5000" })).toBe(
      labelOf("notificationBody", undefined),
    );
  });

  describe("time zones", () => {
    const zone = process.env.TZ;
    afterEach(() => {
      process.env.TZ = zone;
    });

    it("writes a deadline in Vietnam time", () => {
      for (const tz of ["UTC", "America/Los_Angeles"]) {
        process.env.TZ = tz;
        const params = { ...ORDER, amount: "1000", deadline: DEADLINE };
        expect(body("RETURN_REQUESTED_SELLER", params)).toContain(
          "trước 00:00:00 3/11/2026.",
        );
        expect(body("ORDER_COMPLETED_BUYER", params)).toContain(
          "đến 00:00:00 3/11/2026.",
        );
        expect(
          body("RETURN_REQUESTED_SELLER", { ...params, deadline: undefined }),
        ).toBe("Đơn #o1 có yêu cầu trả hàng, hoàn 1.000đ. Hãy trả lời.");
      }
    });
  });

  it("maps every parameter of the contract", () => {
    const params = new NotificationParams({
      orderId: "o1",
      listingId: "l1",
      listingTitle: "Áo",
      senderName: "an",
      trackingCode: "CC1",
      amount: 5n,
      previousAmount: 6n,
      xu: 7n,
      currency: "VND",
      stock: 1,
      deadline: { seconds: BigInt(Date.parse(DEADLINE) / 1000) },
      moderationReason: 99 as ModerationReason,
      messageExcerpt: "chào",
      senderErased: false,
      parcelReason: 99 as ParcelReason,
      cancelReason: 99 as CancelReason,
      undoKind: 99 as UndoKind,
      returnReason: 99 as ReturnReason,
      rejectReason: 99 as ReturnRejectReason,
      paymentMethod: 99 as PaymentMethod,
      payoutFailure: 99 as PayoutFailure,
      payoutRejectReason: 99 as PayoutRejectReason,
      debtCause: 99 as SellerDebtCause,
      adjustmentReason: 99 as AdjustmentReason,
      unmatchedReason: 99 as UnmatchedMoneyReason,
      units: 2,
      orderMoneyHeld: true,
      cashState: 99 as UndoMoneyState,
    });
    const view = mapNotification(
      new Notification({
        id: "n1",
        type: NotificationType.MONEY,
        audience: NotificationAudience.SELLER,
        linkUrl: "/seller/orders/o1",
        code: NotificationCode.REFUND_DECIDED_SELLER,
        params,
      }),
    );
    expect(view).toMatchObject({
      id: "n1",
      type: NotificationType.MONEY,
      audience: NotificationAudience.SELLER,
      linkUrl: "/seller/orders/o1",
      code: "REFUND_DECIDED_SELLER",
    });
    expect(Object.keys(view.params ?? {}).sort()).toEqual(
      NotificationParams.fields
        .list()
        .map((f) => f.localName)
        .sort(),
    );
    expect(view.params).toMatchObject({
      deadline: DEADLINE,
      undoKind: "UNKNOWN",
      returnReason: "UNKNOWN",
      rejectReason: "UNKNOWN",
      paymentMethod: "UNKNOWN",
      cancelReason: "UNKNOWN",
      payoutFailure: "UNKNOWN",
      payoutRejectReason: "UNKNOWN",
      debtCause: "UNKNOWN",
      adjustmentReason: "UNKNOWN",
      unmatchedReason: "UNKNOWN",
      units: 2,
      cashState: "UNKNOWN",
      orderMoneyHeld: true,
    });
    expect(mapNotification(new Notification({ id: "n2" })).params).toBe(
      undefined,
    );
  });

  it("a claim without goods is not called a return", () => {
    const claim = {
      ...ORDER,
      amount: "1000",
      undoKind: "RETURN",
      returnReason: "DAMAGED",
    };
    expect(noticeText(notice("REFUND_REQUESTED_SELLER", claim))).toEqual({
      title: "Yêu cầu hoàn tiền mới",
      body: "Đơn #o1 có yêu cầu hoàn 1.000đ và không trả hàng: sản phẩm bị hư hỏng. Hãy trả lời.",
    });
    expect(
      noticeText(
        notice("RETURN_REQUESTED_SELLER", {
          ...ORDER,
          amount: "1000",
          units: 2,
        }),
      ),
    ).toEqual({
      title: "Yêu cầu trả hàng mới",
      body: "Đơn #o1 có yêu cầu trả hàng (2 sản phẩm), hoàn 1.000đ. Hãy trả lời.",
    });
    for (const [code, params] of [
      ["REFUND_SCHEDULED_BUYER", claim],
      ["REFUND_SCHEDULED_SELLER", claim],
      [
        "RETURN_REJECTED_BUYER",
        { ...ORDER, rejectReason: "SETTLED_WITH_BUYER" },
      ],
      ["REFUND_NOTHING_DUE_BUYER", ORDER],
    ] as const) {
      const text = noticeText(notice(code, params));
      expect(`${text.title} ${text.body}`, code).not.toMatch(/trả hàng/);
    }
  });

  it("asks the seller about the units that come back", () => {
    const asked =
      " Khi nhận lại 2 sản phẩm, hãy báo bao nhiêu sản phẩm bán lại được.";
    const params = { ...ORDER, amount: "1000", units: 2 };
    expect(body("SELLER_OWES_CASH_SELLER", params)).toContain(asked);
    expect(
      body("REFUND_DECIDED_SELLER", {
        ...params,
        amount: "0",
        undoKind: "RETURN",
        returnReason: "DAMAGED",
      }),
    ).toBe(
      `Đơn #o1: yêu cầu được chấp nhận, không có tiền hoàn: sản phẩm bị hư hỏng.${asked}`,
    );
    expect(body("RETURN_REQUESTED_SELLER", { ...params, amount: "0" })).toBe(
      "Đơn #o1 có yêu cầu trả hàng (2 sản phẩm), không có tiền hoàn. Hãy trả lời.",
    );
    expect(body("REFUND_SCHEDULED_SELLER", ORDER)).toBe(
      "Đơn #o1: yêu cầu đã được duyệt thay bạn, không có tiền hoàn.",
    );
    expect(body("REFUND_NOTHING_DUE_BUYER", ORDER)).toBe(
      "Đơn #o1: yêu cầu được chấp nhận. Không có thêm khoản tiền nào được hoàn.",
    );
  });

  it("writes one returned unit in English without a plural", () => {
    const params = { ...ORDER, amount: "1000", units: 1 };
    const english = (code: string) =>
      noticeText(notice(code, params), "en").body;
    expect(english("RETURN_REQUESTED_SELLER")).toContain(" (units: 1)");
    expect(english("SELLER_OWES_CASH_SELLER")).toContain(
      " When the goods are back (units: 1), say how many can be sold again.",
    );
  });
});
