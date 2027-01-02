import { Timestamp } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { ErrorInfo } from "@fe-platform/contract/errors";
import {
  AdjustmentReason,
  ReconciliationRule,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";

import { createAdjustment, listAdjustments } from "./adjustments";
import { makeClients } from "./client";

vi.mock("./client", () => ({ makeClients: vi.fn() }));
vi.mock("./session", () => ({ getToken: () => "t" }));

const call = vi.fn();

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(makeClients).mockReturnValue({
    payment: { createAdjustment: call, listAdjustments: call },
  } as never);
});

const fails = (code: Code) => new ConnectError("raw upstream", code);
const refusal = (code: Code, reason: string) =>
  new ConnectError("raw upstream", code, undefined, [
    new ErrorInfo({ reason, domain: "payment" }),
  ]);
const input = {
  key: "key-1",
  sellerId: "s1",
  amount: -500,
  reason: AdjustmentReason.WRONG_BOOKING,
  expectedBalance: 0,
};

describe("createAdjustment", () => {
  it("sends a batch with the balance, also 0", async () => {
    call.mockResolvedValue({ settledItems: [] });
    await createAdjustment({ ...input, batchId: "sale:o1" });
    expect(call).toHaveBeenCalledWith(
      {
        sellerId: "s1",
        amount: -500n,
        reason: AdjustmentReason.WRONG_BOOKING,
        idempotencyKey: "key-1",
        expectedBalance: 0n,
        target: { case: "correctsBatchId", value: "sale:o1" },
        alsoSettles: [],
      },
      { timeoutMs: 5000 },
    );
  });

  it("sends an item with its further items and reads the settled ones", async () => {
    const item = { rule: ReconciliationRule.COD_SHARE, subjectId: "o1" };
    const other = { rule: ReconciliationRule.UNDO_BATCH, subjectId: "o1/u1" };
    call.mockResolvedValue({
      alreadyBooked: true,
      settledItems: [item, other],
    });
    expect(
      await createAdjustment({ ...input, item, alsoSettles: [other] }),
    ).toEqual({
      status: "ok",
      alreadyBooked: true,
      settledItems: [item, other],
    });
    expect(call.mock.calls[0][0]).toMatchObject({
      target: { case: "item", value: item },
      alsoSettles: [other],
    });
  });

  it("sends no target for a repayment", async () => {
    call.mockResolvedValue({ settledItems: [] });
    await createAdjustment({
      ...input,
      amount: 5,
      reason: AdjustmentReason.DEBT_REPAID,
    });
    expect(call.mock.calls[0][0].target).toBeUndefined();
  });

  it.each([
    ["ADJUSTMENT_KEY_TAKEN", "key_taken"],
    ["ADJUSTMENT_TARGET_UNKNOWN", "target_unknown"],
    ["ADJUSTMENT_ALREADY_MADE", "already_made"],
    ["ADJUSTMENT_BOOKING_MISSING", "booking_missing"],
    ["ADJUSTMENT_OTHER_ITEM_OPEN", "other_item_open"],
    ["ADJUSTMENT_PAYOUT_OPEN", "payout_open"],
    ["ADJUSTMENT_BALANCE_CHANGED", "balance_changed"],
    ["ADJUSTMENT_ABOVE_DEBT", "above_debt"],
    ["ADJUSTMENT_SELLER_ERASED", "seller_erased"],
  ])("names the refusal %s", async (reason, status) => {
    call.mockRejectedValue(refusal(Code.FailedPrecondition, reason));
    expect(await createAdjustment(input)).toEqual({
      status,
      words: expect.any(String),
    });
  });

  it.each([
    [Code.InvalidArgument, "invalid"],
    [Code.PermissionDenied, "forbidden"],
    [Code.Unauthenticated, "unauthenticated"],
    [Code.Unavailable, "unavailable"],
    [Code.DeadlineExceeded, "unknown"],
    [Code.Internal, "unknown"],
  ])("maps code %s", async (code, status) => {
    call.mockRejectedValue(fails(code));
    expect(await createAdjustment(input)).toEqual({ status });
  });
});

describe("listAdjustments", () => {
  it("asks for 20 of a seller and maps the rows", async () => {
    call.mockResolvedValue({
      adjustments: [
        {
          id: "a1",
          sellerId: "s1",
          orderId: "o1",
          amount: -5n,
          reason: AdjustmentReason.WRONG_BOOKING,
          correctsBatchId: "sale:o1",
          createdAt: Timestamp.fromDate(new Date("2026-12-01T00:00:00Z")),
        },
        {
          id: "a2",
          sellerId: "s1",
          orderId: "",
          amount: 5n,
          reason: AdjustmentReason.DEBT_REPAID,
          correctsBatchId: "",
          item: { rule: ReconciliationRule.PAYOUT_ENTRY, subjectId: "p1" },
        },
      ],
      page: { nextCursor: "n" },
    });
    expect(await listAdjustments("s1", "c")).toEqual({
      status: "ok",
      nextCursor: "n",
      rows: [
        {
          id: "a1",
          sellerId: "s1",
          orderId: "o1",
          amount: -5,
          reason: AdjustmentReason.WRONG_BOOKING,
          batchId: "sale:o1",
          item: null,
          createdAt: "2026-12-01T00:00:00.000Z",
        },
        {
          id: "a2",
          sellerId: "s1",
          orderId: "",
          amount: 5,
          reason: AdjustmentReason.DEBT_REPAID,
          batchId: "",
          item: { rule: ReconciliationRule.PAYOUT_ENTRY, subjectId: "p1" },
          createdAt: "",
        },
      ],
    });
    expect(call).toHaveBeenCalledWith(
      { sellerId: "s1", page: { cursor: "c", pageSize: 20 } },
      { timeoutMs: 5000 },
    );
  });

  it.each([
    [Code.Unauthenticated, "unauthenticated"],
    [Code.PermissionDenied, "forbidden"],
    [Code.Internal, "unavailable"],
  ])("maps a failed read %s", async (code, status) => {
    call.mockRejectedValue(fails(code));
    expect(await listAdjustments("", "")).toEqual({ status });
  });
});
