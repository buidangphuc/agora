import { Code, ConnectError } from "@connectrpc/connect";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { PayoutStatus } from "@fe-platform/contract/platform/payment/v1/payment_pb";

import { makeClients } from "./client.js";
import {
  getOrderSettlement,
  getWalletBalance,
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
    getWalletBalance: vi.fn(),
    listPayoutHistory: vi.fn(),
    requestPayout: vi.fn(),
    ...rpcs,
  };
  vi.mocked(makeClients).mockReturnValue({ payment } as never);
  return payment;
}

beforeEach(() => vi.clearAllMocks());

describe("getWalletBalance", () => {
  it("maps the part that waits for a ruled cash", async () => {
    const payment = stubPayment({
      getWalletBalance: vi.fn().mockResolvedValue({
        balance: 800000n,
        withdrawable: 300000n,
        held: 500000n,
        heldForRulings: 75290n,
      }),
    });
    expect(await getWalletBalance("s1")).toEqual({
      balance: 800000,
      withdrawable: 300000,
      held: 500000,
      heldForRulings: 75290,
    });
    expect(payment.getWalletBalance).toHaveBeenCalledWith({ sellerId: "s1" });
  });

  it("reads nothing as held when the call fails", async () => {
    stubPayment({
      getWalletBalance: vi.fn().mockRejectedValue(new Error("down")),
    });
    expect(await getWalletBalance("s1")).toEqual({
      balance: 0,
      withdrawable: 0,
      held: 0,
      heldForRulings: 0,
    });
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
