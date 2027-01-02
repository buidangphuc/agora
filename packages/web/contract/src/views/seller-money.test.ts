import { describe, expect, it } from "vitest";

import { PayoutStatus } from "../generated/platform/payment/v1/payment_pb";
import { labelOf } from "./labels";
import { type ViewNoticeParams, noticeText } from "./notifications";

const LANGUAGES = ["vi", "en"] as const;

const TRANSFERRED = /đã (được )?chuyển (tiền|khoản)|\btransferred\b/i;

const PAYOUT_NOTICES: [string, ViewNoticeParams][] = [
  ["PAYOUT_APPROVED_SELLER", { amount: "5000" }],
  ["PAYOUT_PAID_SELLER", { amount: "5000" }],
  [
    "PAYOUT_FAILED_SELLER",
    { amount: "5000", payoutFailure: "RETURNED_BY_BANK" },
  ],
  [
    "PAYOUT_REJECTED_SELLER",
    { amount: "5000", payoutRejectReason: "NOT_COVERED" },
  ],
  ["MONEY_RELEASED_SELLER", { orderId: "o1", amount: "5000" }],
  ["DEBT_OPENED_SELLER", { amount: "5000", debtCause: "REFUND" }],
  ["DEBT_CLOSED_SELLER", { amount: "5000", adjustmentReason: "DEBT_REPAID" }],
  [
    "WALLET_CREDITED_SELLER",
    { amount: "5000", adjustmentReason: "DEBT_REPAID" },
  ],
  [
    "WALLET_DEBITED_SELLER",
    { amount: "5000", adjustmentReason: "WRONG_BOOKING" },
  ],
];

const written = (
  code: string,
  params: ViewNoticeParams,
  language: (typeof LANGUAGES)[number],
) => {
  const { title, body } = noticeText({ code, params }, language);
  return `${title} ${body}`;
};

describe("the words of the seller's money", () => {
  it("says that a payout was transferred only when it was", () => {
    for (const language of LANGUAGES) {
      for (const set of ["payoutStatus", "payoutStatusStaff"] as const) {
        for (const status of Object.values(PayoutStatus)) {
          if (typeof status !== "string") continue;
          const text = labelOf(set, status, language);
          if (status === "COMPLETED") expect(text).toMatch(TRANSFERRED);
          else expect(text, `${set} ${status}`).not.toMatch(TRANSFERRED);
        }
      }
      for (const [code, params] of PAYOUT_NOTICES) {
        const text = written(code, params, language);
        if (code === "PAYOUT_PAID_SELLER") expect(text).toMatch(TRANSFERRED);
        else expect(text, code).not.toMatch(TRANSFERRED);
      }
    }
    const approved = PAYOUT_NOTICES[0];
    expect(written(...approved, "vi")).toContain("Agora sẽ chuyển khoản");
    expect(written(...approved, "en")).toContain("Agora will transfer");
    const released = PAYOUT_NOTICES[4];
    for (const language of LANGUAGES)
      expect(written(...released, language)).not.toMatch(/rút|withdraw/i);
    expect(written(...released, "vi")).not.toMatch(/không còn bị giữ/i);
    expect(written(...released, "en")).not.toMatch(/no longer held/i);
  });

  it("says nothing about the order after a wrong amount", () => {
    const params = { amount: "5000", unmatchedReason: "WRONG_AMOUNT" };
    const body = (orderId: string | undefined, language: "vi" | "en") =>
      noticeText(
        { code: "UNMATCHED_MONEY_BUYER", params: { ...params, orderId } },
        language,
      ).body;
    expect(body("o1", "vi")).toBe(
      "Agora nhận được 5.000đ của đơn #o1 và sẽ trả lại đủ: số tiền khác với số cần trả.",
    );
    expect(body(undefined, "vi")).toBe(
      "Agora nhận được 5.000đ và sẽ trả lại đủ: số tiền khác với số cần trả.",
    );
    expect(body("o1", "en")).toBe(
      "Agora received 5,000đ of order #o1 and will return all of it: the amount is not the one to pay.",
    );
    expect(body(undefined, "en")).toBe(
      "Agora received 5,000đ and will return all of it: the amount is not the one to pay.",
    );
    for (const orderId of ["o1", undefined])
      for (const language of LANGUAGES)
        expect(body(orderId, language)).not.toMatch(
          /thanh toán|đã hủy|\bpaid\b|cancelled/i,
        );
  });

  it("does not say that a debt is gone after a partial write-off", () => {
    const gone =
      /không còn âm|được bù đủ|đã trả nợ|no longer|covered|\bpaid\b/i;
    const credit = (adjustmentReason: string, language: "vi" | "en") =>
      written(
        "WALLET_CREDITED_SELLER",
        { amount: "5000", adjustmentReason },
        language,
      );
    expect(credit("DEBT_WRITTEN_OFF", "vi")).toContain(
      "Ví được cộng 5.000đ: Agora xóa nợ.",
    );
    expect(credit("DEBT_WRITTEN_OFF", "en")).toContain(
      "Your wallet got 5,000đ: a write-off by Agora.",
    );
    expect(credit("DEBT_REPAID", "vi")).toContain(
      "Agora đã nhận tiền chuyển khoản để trả nợ",
    );
    expect(credit("DEBT_REPAID", "en")).toContain(
      "Agora received a transfer meant for a debt",
    );
    for (const language of LANGUAGES) {
      for (const reason of ["DEBT_WRITTEN_OFF", "DEBT_REPAID"])
        expect(credit(reason, language), reason).not.toMatch(gone);
      const closed = written(
        "DEBT_CLOSED_SELLER",
        { amount: "15000", adjustmentReason: "WRONG_BOOKING" },
        language,
      );
      expect(closed).toMatch(/không còn âm|no longer below zero/);
    }
  });
});
