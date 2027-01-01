import { describe, expect, it } from "vitest";

import {
  AdjustmentReason,
  ReconciliationRule,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";

import {
  type AdjustmentTarget,
  amountOf,
  defaultsOf,
  hasFurtherItems,
  isValidAdjustment,
  reasonOf,
} from "./adjustment";

const line: AdjustmentTarget = {
  kind: "line",
  sellerId: "s-1",
  batchId: "sale:o-1",
  orderId: "o-1",
  type: 1,
  amount: -25000,
  batchAmount: 475000,
  balance: 0,
};
const item: AdjustmentTarget = {
  kind: "item",
  sellerId: "s-1",
  item: { rule: ReconciliationRule.UNDO_BATCH, subjectId: "o-1/u-1" },
  orderId: "o-1",
  proposedAmount: -1000,
  balance: null,
};
const repaid: AdjustmentTarget = {
  kind: "repaid",
  sellerId: "s-1",
  debt: 20000,
  balance: -20000,
};

const valid = {
  key: "k-1",
  sellerId: "s-1",
  amount: -20000,
  reason: AdjustmentReason.WRONG_BOOKING,
  expectedBalance: 0,
  batchId: "sale:o-1",
};
const further = { rule: ReconciliationRule.COD_SHARE, subjectId: "o-1" };
const target = {
  rule: ReconciliationRule.UNDO_BATCH,
  subjectId: "o-1/u-1",
};

describe("the amount that staff type", () => {
  it.each(["1.000", "-5", "0", "1,5", "", "abc", "9007199254740993"])(
    "refuses %s",
    (text) => {
      expect(amountOf(text)).toBeNull();
    },
  );

  it("reads whole đồng", () => {
    expect(amountOf(" 20000 ")).toBe(20000);
  });
});

describe("what a form opens with", () => {
  it("takes the whole batch back, the proposal and the debt", () => {
    expect(defaultsOf(line)).toEqual({ direction: "take", amount: "475000" });
    expect(defaultsOf(item)).toEqual({ direction: "take", amount: "1000" });
    expect(defaultsOf({ ...item, proposedAmount: 500 })).toEqual({
      direction: "add",
      amount: "500",
    });
    expect(defaultsOf(repaid)).toEqual({ direction: "add", amount: "20000" });
    expect(defaultsOf({ ...repaid, debt: 0 })).toEqual({
      direction: "add",
      amount: "",
    });
  });

  it("fits the reason to the target", () => {
    expect(reasonOf(line)).toBe(AdjustmentReason.WRONG_BOOKING);
    expect(reasonOf(item)).toBe(AdjustmentReason.WRONG_BOOKING);
    expect(reasonOf(repaid)).toBe(AdjustmentReason.DEBT_REPAID);
    expect(reasonOf({ ...repaid, kind: "written_off" })).toBe(
      AdjustmentReason.DEBT_WRITTEN_OFF,
    );
  });

  it("has further items only with an order", () => {
    expect(hasFurtherItems(line)).toBe(true);
    expect(hasFurtherItems(item)).toBe(true);
    expect(hasFurtherItems({ ...line, orderId: "" })).toBe(false);
    expect(
      hasFurtherItems({
        ...item,
        item: { rule: ReconciliationRule.PAYOUT_ENTRY, subjectId: "p-1" },
      }),
    ).toBe(false);
    expect(hasFurtherItems(repaid)).toBe(false);
    expect(hasFurtherItems({ ...repaid, kind: "written_off" })).toBe(false);
  });
});

describe("a correction before the call", () => {
  it("accepts a line, an item and the two debt reasons", () => {
    expect(isValidAdjustment(valid, "o-1")).toBe(true);
    expect(
      isValidAdjustment(
        {
          ...valid,
          batchId: undefined,
          item: target,
          alsoSettles: [further],
        },
        "o-1",
      ),
    ).toBe(true);
    for (const reason of [
      AdjustmentReason.DEBT_REPAID,
      AdjustmentReason.DEBT_WRITTEN_OFF,
    ]) {
      expect(
        isValidAdjustment(
          { ...valid, reason, amount: 5000, batchId: undefined },
          "",
        ),
      ).toBe(true);
    }
  });

  it.each([
    ["an amount of 0", { amount: 0 }],
    ["a fraction", { amount: 1.5 }],
    ["an amount that is text", { amount: "5" }],
    ["no expected balance", { expectedBalance: undefined }],
    ["a wrong key", { key: "a b" }],
    ["a long key", { key: "k".repeat(65) }],
    ["no seller", { sellerId: "" }],
    ["a batch with a space", { batchId: "sale: o-1" }],
    [
      "a subject with a space",
      { batchId: undefined, item: { ...target, subjectId: "a b" } },
    ],
    ["an unknown rule", { batchId: undefined, item: { ...target, rule: 0 } }],
    ["a batch and an item", { item: target }],
    ["no target", { batchId: undefined }],
    [
      "a debt reason with a target",
      { reason: AdjustmentReason.DEBT_REPAID, amount: 5000 },
    ],
    [
      "a negative repayment",
      { reason: AdjustmentReason.DEBT_REPAID, batchId: undefined },
    ],
    ["no reason", { reason: AdjustmentReason.UNSPECIFIED }],
    [
      "a further item of ORDER_ZERO",
      {
        alsoSettles: [
          { rule: ReconciliationRule.ORDER_ZERO, subjectId: "o-1" },
        ],
      },
    ],
    [
      "a further item of PAYOUT_ENTRY",
      {
        alsoSettles: [
          { rule: ReconciliationRule.PAYOUT_ENTRY, subjectId: "p-1" },
        ],
      },
    ],
    [
      "the target as a further item",
      { batchId: undefined, item: target, alsoSettles: [target] },
    ],
    ["a further item twice", { alsoSettles: [further, further] }],
    [
      "21 further items",
      {
        alsoSettles: Array.from({ length: 21 }, (_, i) => ({
          ...further,
          subjectId: `o-${i}`,
        })),
      },
    ],
    [
      "a further item beside a payout",
      {
        batchId: undefined,
        item: { rule: ReconciliationRule.PAYOUT_ENTRY, subjectId: "p-1" },
        alsoSettles: [further],
      },
    ],
  ])("refuses %s", (_name, over) => {
    expect(isValidAdjustment({ ...valid, ...over }, "o-1")).toBe(false);
  });

  it("refuses further items without an order of the target", () => {
    expect(isValidAdjustment({ ...valid, alsoSettles: [further] }, "")).toBe(
      false,
    );
  });
});
