import { Code, ConnectError } from "@connectrpc/connect";
import { beforeEach, describe, expect, it, vi } from "vitest";

import {
  PaymentMethod,
  PaymentRefundSource,
  PaymentStatus,
  PayoutStatus,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";

import { makeClients } from "./client.js";
import {
  getOrderSettlement,
  getPayment,
  listPayoutHistory,
  requestPayout,
} from "./payment.js";

vi.mock("./client.js", () => ({ makeClients: vi.fn() }));
vi.mock("./session.js", () => ({
  getToken: vi.fn(() => "test-token"),
  SESSION_COOKIE: "session",
}));

function stubPayment(rpcs: Record<string, ReturnType<typeof vi.fn>>) {
  const payment = {
    getOrderSettlement: vi.fn(),
    getPayment: vi.fn(),
    listPayoutHistory: vi.fn(),
    requestPayout: vi.fn(),
    ...rpcs,
  };
  vi.mocked(makeClients).mockReturnValue({ payment } as never);
  return payment;
}

const protoTx = {
  id: "tx1",
  orderId: "o1",
  buyerId: "b1",
  amount: 120000n,
  currency: "VND",
  method: PaymentMethod.MOCK_MOMO,
  status: PaymentStatus.PENDING,
  providerReference: "ref1",
  createdAt: { seconds: 1_700_000_000 },
  refundedAmount: 0n,
  refunds: [],
};

beforeEach(() => vi.clearAllMocks());

describe("payment gateway wrapper", () => {
  it("getPayment maps the refunded amount and the refunds", async () => {
    stubPayment({
      getPayment: vi.fn().mockResolvedValue({
        transaction: {
          ...protoTx,
          status: PaymentStatus.PARTIALLY_REFUNDED,
          refundedAmount: 100000n,
          refundedXu: 20000n,
          refunds: [
            {
              id: "f1",
              source: PaymentRefundSource.RETURN,
              sourceId: "r1",
              requestedAmount: 300000n,
              amount: 100000n,
              xuAmount: 20000n,
              reason: "return_refunded",
            },
          ],
        },
      }),
    });
    const tx = await getPayment(undefined, "o1");
    expect(tx).toMatchObject({
      refundedAmount: 100000,
      refundedXu: 20000,
      statusText: "Đã chấp nhận hoàn một phần",
    });
    expect(tx?.refunds).toEqual([
      {
        id: "f1",
        source: PaymentRefundSource.RETURN,
        sourceId: "r1",
        requestedAmount: 300000,
        amount: 100000,
        xuAmount: 20000,
        reason: "return_refunded",
      },
    ]);
  });

  it("getPayment returns null on error", async () => {
    stubPayment({ getPayment: vi.fn().mockRejectedValue(new Error("x")) });
    await expect(getPayment("tx1")).resolves.toBeNull();
  });
});

describe("requestPayout", () => {
  it("sends the bank details and the idempotency key", async () => {
    const payment = stubPayment({
      requestPayout: vi.fn().mockResolvedValue({ payout: undefined }),
    });
    await requestPayout(
      "s1",
      {
        amount: 5000,
        bankCode: "VCB",
        accountNumber: "0123456789",
        accountName: "NGUYEN VAN A",
      },
      "key-1",
    );
    expect(payment.requestPayout).toHaveBeenCalledWith({
      sellerId: "s1",
      amount: 5000n,
      bankCode: "VCB",
      accountNumber: "0123456789",
      accountName: "NGUYEN VAN A",
      idempotencyKey: "key-1",
    });
  });
});

describe("listPayoutHistory", () => {
  it("maps the status and the reason and drops the account details", async () => {
    const createdAt = { seconds: 1_796_146_200n };
    const base = {
      bankCode: "VCB",
      accountNumber: "0123456789",
      accountName: "NGUYEN VAN A",
      resolutionReason: "",
      createdAt,
    };
    const payment = stubPayment({
      listPayoutHistory: vi.fn().mockResolvedValue({
        payouts: [
          {
            ...base,
            id: "p2",
            amount: 150000n,
            status: PayoutStatus.REJECTED,
            resolutionReason: "Sai số tài khoản",
          },
          { ...base, id: "p1", amount: 1n, status: PayoutStatus.COMPLETED },
          { ...base, id: "p0", amount: 1n, status: PayoutStatus.PENDING },
          { ...base, id: "p8", amount: 1n, status: PayoutStatus.PROCESSING },
          { ...base, id: "p9", amount: 1n, status: 99 as PayoutStatus },
        ],
      }),
    });
    const res = await listPayoutHistory("s1");
    expect(payment.listPayoutHistory).toHaveBeenCalledWith({ sellerId: "s1" });
    expect(res[0]).toEqual({
      id: "p2",
      amount: 150000,
      bankCode: "VCB",
      status: "REJECTED",
      reason: "Sai số tài khoản",
      createdAt: "2/12/2026",
    });
    expect(res.map((p) => p.status)).toEqual([
      "REJECTED",
      "COMPLETED",
      "PENDING",
      "PROCESSING",
      "UNKNOWN",
    ]);
  });

  it("rejects when the call fails", async () => {
    stubPayment({
      listPayoutHistory: vi
        .fn()
        .mockRejectedValue(new ConnectError("down", Code.Unavailable)),
    });
    await expect(listPayoutHistory("s1")).rejects.toThrow();
  });
});

describe("getOrderSettlement", () => {
  const resp = {
    orderId: "o1",
    credited: 310000n,
    commission: 14000n,
    commissionReversed: 0n,
    refundDeducted: 0n,
    net: 296000n,
    commissionRateBps: 500,
  };

  it("Breakdown of a settled order: maps amounts and rate bps to percent, 2 s timeout", async () => {
    const payment = stubPayment({
      getOrderSettlement: vi.fn().mockResolvedValue(resp),
    });
    const res = await getOrderSettlement("o1");
    expect(payment.getOrderSettlement).toHaveBeenCalledWith(
      { orderId: "o1" },
      { timeoutMs: 2000 },
    );
    expect(res).toEqual({
      credited: 310000,
      commission: 14000,
      commissionRatePercent: 5,
      commissionReversed: 0,
      refundDeducted: 0,
      xuClawback: 0,
      platformVoucherClawback: 0,
      compensation: 0,
      net: 296000,
    });
  });

  it("Breakdown of a settled order: keeps a fractional percent rate", async () => {
    stubPayment({
      getOrderSettlement: vi
        .fn()
        .mockResolvedValue({ ...resp, commissionRateBps: 250 }),
    });
    expect((await getOrderSettlement("o1"))?.commissionRatePercent).toBe(2.5);
  });

  it("Zero commission is shown, not hidden: zero commission and rate map to 0", async () => {
    stubPayment({
      getOrderSettlement: vi.fn().mockResolvedValue({
        ...resp,
        commission: 0n,
        commissionRateBps: 0,
        net: 310000n,
      }),
    });
    expect(await getOrderSettlement("o1")).toMatchObject({
      commission: 0,
      commissionRatePercent: 0,
      net: 310000,
    });
  });

  it("maps the voucher part taken back and the compensation", async () => {
    stubPayment({
      getOrderSettlement: vi.fn().mockResolvedValue({
        ...resp,
        platformVoucherClawback: 2518n,
        compensation: 21393n,
      }),
    });
    const res = await getOrderSettlement("o1");
    expect(res?.platformVoucherClawback).toBe(2518);
    expect(res?.compensation).toBe(21393);
  });

  it("maps int64 settlement amounts without rounding", async () => {
    stubPayment({
      getOrderSettlement: vi.fn().mockResolvedValue({
        ...resp,
        credited: 9007199254740000n,
        commission: 450359962737000n,
        net: 9007199254740000n - 450359962737000n,
      }),
    });
    const res = await getOrderSettlement("o1");
    expect(res?.credited).toBe(9007199254740000);
    expect(res?.commission).toBe(450359962737000);
    expect(res?.net).toBe(8556839292003000);
  });

  it("Unsettled order shows the not-settled state: NOT_FOUND resolves to null", async () => {
    stubPayment({
      getOrderSettlement: vi
        .fn()
        .mockRejectedValue(new ConnectError("none", Code.NotFound)),
    });
    expect(await getOrderSettlement("o1")).toBeNull();
  });

  it("Settlement service failure degrades only the card: UNAVAILABLE rejects", async () => {
    stubPayment({
      getOrderSettlement: vi
        .fn()
        .mockRejectedValue(new ConnectError("down", Code.Unavailable)),
    });
    await expect(getOrderSettlement("o1")).rejects.toThrow();
  });

  it("Settlement service failure degrades only the card: deadline exceeded rejects", async () => {
    stubPayment({
      getOrderSettlement: vi
        .fn()
        .mockRejectedValue(new ConnectError("slow", Code.DeadlineExceeded)),
    });
    await expect(getOrderSettlement("o1")).rejects.toThrow();
  });
});
