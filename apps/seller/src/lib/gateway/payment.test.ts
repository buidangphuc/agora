import { Code, ConnectError } from "@connectrpc/connect";
import { beforeEach, describe, expect, it, vi } from "vitest";

import {
  PayoutFailure,
  PayoutRejectReason,
  PayoutStatus,
  SellerDebtCause,
  WalletEntryStatus,
  WalletTransactionType,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";

import { makeClients } from "./client.js";
import {
  getOrderStatement,
  getWalletBalance,
  listLedgerEntries,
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
    getOrderStatement: vi.fn(),
    getWalletBalance: vi.fn(),
    listLedgerEntries: vi.fn(),
    listPayoutHistory: vi.fn(),
    requestPayout: vi.fn(),
    ...rpcs,
  };
  vi.mocked(makeClients).mockReturnValue({ payment } as never);
  return payment;
}

beforeEach(() => vi.clearAllMocks());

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
      createdAt,
      failure: PayoutFailure.UNSPECIFIED,
      rejectReason: PayoutRejectReason.UNSPECIFIED,
      transferCode: "",
    };
    const payment = stubPayment({
      listPayoutHistory: vi.fn().mockResolvedValue({
        payouts: [
          {
            ...base,
            id: "p2",
            amount: 150000n,
            status: PayoutStatus.REJECTED,
            rejectReason: PayoutRejectReason.WRONG_ACCOUNT,
          },
          { ...base, id: "p1", amount: 1n, status: PayoutStatus.COMPLETED },
          { ...base, id: "p0", amount: 1n, status: PayoutStatus.PENDING },
          { ...base, id: "p8", amount: 1n, status: PayoutStatus.PROCESSING },
          { ...base, id: "p7", amount: 1n, status: PayoutStatus.FAILED },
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
      failure: PayoutFailure.UNSPECIFIED,
      rejectReason: PayoutRejectReason.WRONG_ACCOUNT,
      createdAt: "2/12/2026",
      paidAt: "",
      transferCode: "",
    });
    expect(res.map((p) => p.status)).toEqual([
      "REJECTED",
      "COMPLETED",
      "PENDING",
      "PROCESSING",
      "FAILED",
      "UNKNOWN",
    ]);
  });

  it("maps the reasons and the transfer of a payout and drops the account details", async () => {
    stubPayment({
      listPayoutHistory: vi.fn().mockResolvedValue({
        payouts: [
          {
            id: "p1",
            amount: 9007199254740000n,
            bankCode: "VCB",
            accountNumber: "0123456789",
            accountName: "NGUYEN VAN A",
            status: PayoutStatus.FAILED,
            failure: PayoutFailure.RETURNED_BY_BANK,
            rejectReason: PayoutRejectReason.UNSPECIFIED,
            createdAt: { seconds: 1_796_146_200n },
            paidAt: { seconds: 1_799_200_800n },
            transferCode: "AGR0TEST0TEST01",
          },
        ],
      }),
    });
    expect(await listPayoutHistory("s1")).toStrictEqual([
      {
        id: "p1",
        amount: 9007199254740000,
        bankCode: "VCB",
        status: "FAILED",
        failure: PayoutFailure.RETURNED_BY_BANK,
        rejectReason: PayoutRejectReason.UNSPECIFIED,
        createdAt: "2/12/2026",
        paidAt: "6/1/2027",
        transferCode: "AGR0TEST0TEST01",
      },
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

const at = { seconds: 1_799_200_800n };

const line = {
  id: "e1",
  sellerId: "s1",
  entryType: WalletTransactionType.COMMISSION,
  entryStatus: WalletEntryStatus.COMPLETED,
  amount: -14000n,
  createdAt: at,
  orderId: "order-1",
};

const viewLine = {
  id: "e1",
  sellerId: "s1",
  type: WalletTransactionType.COMMISSION,
  status: WalletEntryStatus.COMPLETED,
  amount: -14000,
  createdAt: "6/1/2027",
  orderId: "order-1",
};

const down = () =>
  vi.fn().mockRejectedValue(new ConnectError("down", Code.Unavailable));

describe("getWalletBalance", () => {
  const balance = {
    balance: -199000n,
    withdrawable: 0n,
    held: 5000n,
    heldForRulings: 0n,
  };

  it("maps the debt of a wallet", async () => {
    const payment = stubPayment({
      getWalletBalance: vi.fn().mockResolvedValue({
        ...balance,
        debt: {
          cause: SellerDebtCause.REFUND,
          orderId: "order-1",
          openedAt: at,
        },
      }),
    });
    expect(await getWalletBalance("s1")).toStrictEqual({
      balance: -199000,
      withdrawable: 0,
      held: 5000,
      heldForRulings: 0,
      debt: {
        cause: SellerDebtCause.REFUND,
        orderId: "order-1",
        since: "6/1/2027",
      },
    });
    expect(payment.getWalletBalance).toHaveBeenCalledWith({ sellerId: "s1" });
  });

  it("maps the part that waits for a ruled cash", async () => {
    stubPayment({
      getWalletBalance: vi.fn().mockResolvedValue({
        balance: 800000n,
        withdrawable: 300000n,
        held: 500000n,
        heldForRulings: 75290n,
      }),
    });
    expect(await getWalletBalance("s1")).toStrictEqual({
      balance: 800000,
      withdrawable: 300000,
      held: 500000,
      heldForRulings: 75290,
      debt: null,
    });
  });

  it("has no debt when the answer has none", async () => {
    stubPayment({ getWalletBalance: vi.fn().mockResolvedValue(balance) });
    expect((await getWalletBalance("s1")).debt).toBeNull();
  });

  it("rejects a failed read of the balance", async () => {
    stubPayment({ getWalletBalance: down() });
    await expect(getWalletBalance("s1")).rejects.toThrow();
  });
});

describe("listLedgerEntries", () => {
  it("reads a page of the ledger behind a cursor with the order of a line", async () => {
    const payment = stubPayment({
      listLedgerEntries: vi.fn().mockResolvedValue({
        entries: [line],
        page: { nextCursor: "c2" },
      }),
    });
    expect(await listLedgerEntries("s1", "c1")).toStrictEqual({
      entries: [viewLine],
      nextCursor: "c2",
    });
    expect(payment.listLedgerEntries).toHaveBeenCalledWith({
      sellerId: "s1",
      page: { cursor: "c1", pageSize: 20 },
    });
  });

  it("rejects a failed read of the ledger", async () => {
    stubPayment({ listLedgerEntries: down() });
    await expect(listLedgerEntries("s1", "")).rejects.toThrow();
  });
});

describe("getOrderStatement", () => {
  const resp = {
    orderId: "order-1",
    sellerId: "s1",
    entries: [line],
    totals: [{ type: WalletTransactionType.COMMISSION, amount: -14000n }],
    net: -14000n,
    commissionRateBps: 250,
    xuCredited: 20000n,
    releasedAt: at,
    cash: { received: 300000n, givenBack: 1000n },
    otherSellerIds: ["s2"],
  };

  async function statement(over: object = {}) {
    stubPayment({
      getOrderStatement: vi.fn().mockResolvedValue({ ...resp, ...over }),
    });
    const read = await getOrderStatement("order-1");
    if (read.status !== "ok") throw new Error(read.status);
    return read.statement;
  }

  it("maps the statement of an order with a limit of 2 s", async () => {
    const payment = stubPayment({
      getOrderStatement: vi.fn().mockResolvedValue(resp),
    });
    expect(await getOrderStatement("order-1")).toStrictEqual({
      status: "ok",
      statement: {
        entries: [viewLine],
        totals: [{ type: WalletTransactionType.COMMISSION, amount: -14000 }],
        net: -14000,
        commissionRatePercent: 2.5,
        xuCredited: 20000,
        releasedAt: "6/1/2027",
        cash: { received: 300000, givenBack: 1000 },
      },
    });
    expect(payment.getOrderStatement).toHaveBeenCalledWith(
      { orderId: "order-1" },
      { timeoutMs: 2000 },
    );
  });

  it("has no cash and no day of release when the answer has none", async () => {
    expect(
      await statement({ cash: undefined, releasedAt: undefined }),
    ).toMatchObject({ cash: null, releasedAt: "" });
  });

  it("maps int64 amounts of a statement without rounding", async () => {
    const res = await statement({
      net: 9007199254740000n,
      totals: [
        { type: WalletTransactionType.PAYOUT, amount: 450359962737000n },
      ],
    });
    expect(res.net).toBe(9007199254740000);
    expect(res.totals[0]?.amount).toBe(450359962737000);
  });

  it("an order without a statement is none", async () => {
    stubPayment({
      getOrderStatement: vi
        .fn()
        .mockRejectedValue(new ConnectError("none", Code.NotFound)),
    });
    expect(await getOrderStatement("order-1")).toStrictEqual({
      status: "none",
    });
  });

  it("a statement that fails or takes too long is unavailable", async () => {
    for (const code of [Code.Unavailable, Code.DeadlineExceeded]) {
      stubPayment({
        getOrderStatement: vi
          .fn()
          .mockRejectedValue(new ConnectError("down", code)),
      });
      expect(await getOrderStatement("order-1")).toStrictEqual({
        status: "unavailable",
      });
    }
  });
});
