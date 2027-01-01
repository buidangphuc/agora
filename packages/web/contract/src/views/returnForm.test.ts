import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";

import {
  ReturnKind,
  ReturnReason,
  ReturnStatus,
  UndoChannel,
} from "../generated/platform/order/v1/order_pb";
import { labelOf } from "./labels";
import {
  type QuotedClaim,
  RETURN_ASKS,
  alreadyAnswered,
  amountAsk,
  kindNote,
  quoteLines,
} from "./returnForm";

const ASKS: { kind: "GOODS" | "REFUND_ONLY"; reason: string }[] = JSON.parse(
  readFileSync(
    resolve(__dirname, "../../../../../contracts/testdata/return-asks.json"),
    "utf8",
  ),
);

const claim = (over: Partial<QuotedClaim> = {}): QuotedClaim => ({
  kind: ReturnKind.GOODS,
  reason: ReturnReason.DEFECTIVE,
  channel: UndoChannel.PROVIDER,
  asked: 429000,
  goods: 397000,
  shipping: 32000,
  shippingLeft: 32000,
  money: 429000,
  xu: 0,
  ...over,
});

const NO_SHIPPING =
  "Chưa gồm phí vận chuyển. Phí này chỉ được hoàn khi bạn trả hết hàng của đơn và lý do là sản phẩm lỗi, hư hỏng hoặc giao sai.";

describe("words of the return form", () => {
  it("offers what the server takes", () => {
    const pairs = Object.entries(RETURN_ASKS).flatMap(([kind, reasons]) =>
      reasons.map((reason) => ({ kind, reason })),
    );
    expect(pairs).toEqual(ASKS);
    const unknown = labelOf("returnReasonChoice", undefined);
    for (const { kind, reason } of pairs) {
      expect(labelOf("returnKindChoice", kind)).not.toBe(unknown);
      expect(labelOf("returnReasonChoice", reason)).not.toBe(unknown);
    }
  });

  it("explains the shipping fee only when one is left", () => {
    for (const { kind, reason } of ASKS) {
      const asks = {
        kind: ReturnKind[kind],
        reason: ReturnReason[reason as keyof typeof ReturnReason],
      };
      const text = (over: Partial<QuotedClaim>) =>
        quoteLines(claim({ ...asks, ...over })).join(" ");
      expect(text({})).toContain("Trong đó có 32.000đ phí vận chuyển.");
      const left = text({ shipping: 0, money: 397000, asked: 397000 });
      if (kind === "GOODS") expect(left).toContain(NO_SHIPPING);
      else expect(left).not.toContain("vận chuyển");
      expect(
        text({ shipping: 0, shippingLeft: 0, money: 397000, asked: 397000 }),
      ).not.toContain("vận chuyển");
    }
  });

  it("writes what comes back and how", () => {
    expect(quoteLines(claim({ xu: 7000, money: 422000 }))).toEqual([
      "Bạn nhận lại 422.000đ và 7.000 xu, dự kiến.",
      "Trong đó có 32.000đ phí vận chuyển.",
    ]);
    expect(
      quoteLines(
        claim({
          channel: UndoChannel.SELLER_CASH,
          money: 300000,
          shipping: 0,
          shippingLeft: 0,
        }),
      ),
    ).toEqual([
      "Bạn nhận lại 300.000đ, dự kiến.",
      "Người bán trả bạn 300.000đ tiền mặt.",
      "Một phần giá trị của đơn đã nằm trong khoản hoàn khác nên số tiền thấp hơn.",
    ]);
    expect(
      quoteLines(
        claim({ asked: 0, goods: 0, shipping: 0, shippingLeft: 0, money: 0 }),
      ),
    ).toEqual(["Voucher đã trả hết tiền hàng nên không có tiền hoàn lại."]);
  });

  it("keeps the shipping fee next to the whole it is part of", () => {
    expect(
      quoteLines(
        claim({
          channel: UndoChannel.SELLER_CASH,
          money: 10000,
          xu: 50000,
          asked: 30000,
          goods: 30000,
          shipping: 30000,
        }),
      ),
    ).toEqual([
      "Bạn nhận lại 10.000đ và 50.000 xu, dự kiến.",
      "Trong đó có 30.000đ phí vận chuyển.",
      "Người bán trả bạn 10.000đ tiền mặt.",
    ]);
  });

  it("says what a claim without goods excludes", () => {
    const without =
      "Không gồm phí vận chuyển. Sau khi gửi, bạn không thể gửi thêm yêu cầu trả hàng cho đơn này, trừ khi yêu cầu này bị từ chối.";
    const blocked =
      "Đơn này đã có yêu cầu hoàn tiền không trả hàng, nên bạn không thể gửi thêm yêu cầu trả hàng.";
    expect(kindNote("REFUND_ONLY", false)).toEqual([without]);
    expect(kindNote("REFUND_ONLY", true)).toEqual([
      blocked,
      "Không gồm phí vận chuyển.",
    ]);
    expect(kindNote("GOODS", true)).toEqual([blocked]);
    expect(kindNote("GOODS", false)).toEqual([]);
    const [first, second] = kindNote("REFUND_ONLY", true, "en");
    expect(first).toContain("cannot request a further return");
    expect(second).toBe("Does not include the shipping fee.");
  });

  it("checks the amount against the limit", () => {
    const max = "Tối đa 100.000đ";
    const asked = (error: string) => ({
      field: true,
      ok: false,
      help: max,
      error,
    });
    expect(amountAsk("", 100000)).toEqual(
      asked("Vui lòng nhập số tiền muốn hoàn."),
    );
    for (const typed of ["0", "1.5", "-1", "abc"]) {
      expect(amountAsk(typed, 100000)).toEqual(
        asked("Số tiền hoàn phải là số nguyên lớn hơn 0."),
      );
    }
    expect(amountAsk("100000", 100000)).toEqual({
      field: true,
      ok: true,
      help: max,
      error: "",
    });
    expect(amountAsk("100001", 100000)).toEqual(
      asked("Chỉ có thể hoàn tối đa 100.000đ."),
    );
    for (const typed of ["", "1"]) {
      expect(amountAsk(typed, 0)).toEqual({
        field: false,
        ok: false,
        help: "Không còn tiền hàng nào có thể hoàn.",
        error: "",
      });
    }
    for (const typed of ["", "0", "1", "100000"]) {
      expect(amountAsk(typed, null).ok).toBe(false);
    }
  });
});

describe("alreadyAnswered", () => {
  it("is every claim that no longer waits", () => {
    expect(alreadyAnswered(ReturnStatus.PENDING)).toBe(false);
    expect(alreadyAnswered(ReturnStatus.APPROVED)).toBe(true);
    expect(alreadyAnswered(ReturnStatus.REJECTED)).toBe(true);
  });
});
