import type { ViewOrderReturn } from "@/lib/gateway/orders";
import {
  ReturnStatus,
  UndoMoneyState,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import { describe, expect, it } from "vitest";
import { refundState, returnActions } from "./returnRefund";

const ret = (status: ReturnStatus) => ({ id: "r1", status }) as ViewOrderReturn;

describe("returnActions", () => {
  it.each([
    [ReturnStatus.PENDING, UndoMoneyState.UNSPECIFIED, ["approve", "reject"]],
    [ReturnStatus.APPROVED, UndoMoneyState.UNSPECIFIED, ["refund", "reject"]],
    [ReturnStatus.REJECTED, UndoMoneyState.UNSPECIFIED, []],
    [ReturnStatus.REFUND_DECIDED, UndoMoneyState.UNSPECIFIED, []],
    [ReturnStatus.REFUND_DECIDED, UndoMoneyState.SELLER_OWES, ["paid"]],
    [ReturnStatus.REFUND_DECIDED, UndoMoneyState.SELLER_SAYS_PAID, []],
    [ReturnStatus.REFUND_DECIDED, UndoMoneyState.SELLER_OWES_RULED, []],
    [ReturnStatus.REFUND_DECIDED, UndoMoneyState.CASH_DONE, []],
    [ReturnStatus.REFUND_DECIDED, UndoMoneyState.CASH_CLOSED, []],
  ])("status %s, cash %s offers %j", (status, state, expected) => {
    expect(returnActions(status, state)).toEqual(expected);
  });
});

describe("refundState", () => {
  it("reads a decided return of an order paid online only", () => {
    const decided = ret(ReturnStatus.REFUND_DECIDED);
    expect(refundState(decided, null, true)).toEqual({ kind: "processing" });
    expect(refundState(decided, null, false)).toEqual({ kind: "none" });
    expect(refundState(ret(ReturnStatus.APPROVED), null, true)).toEqual({
      kind: "none",
    });
  });
});
