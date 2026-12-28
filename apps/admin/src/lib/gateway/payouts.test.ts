import { Timestamp } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { ErrorInfo } from "@fe-platform/contract/errors";
import {
  PayoutOutcome,
  PayoutStatus,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";

import { makeClients } from "./client.js";
import { listPayouts, resolvePayout } from "./payouts.js";

vi.mock("./client.js", () => ({ makeClients: vi.fn() }));
vi.mock("./session.js", () => ({ getToken: vi.fn(() => "test-token") }));

function stub(payment: Record<string, ReturnType<typeof vi.fn>>) {
  vi.mocked(makeClients).mockReturnValue({ payment } as never);
  return payment;
}

const refusal = (code: Code, reason: string) =>
  new ConnectError("payout 0123456789 refused", code, undefined, [
    new ErrorInfo({ reason, domain: "payment" }),
  ]);

const LOG_METHODS = ["log", "info", "warn", "error", "debug"] as const;
let spies: ReturnType<typeof vi.spyOn>[] = [];

beforeEach(() => {
  vi.clearAllMocks();
  spies = LOG_METHODS.map((m) =>
    vi.spyOn(console, m).mockImplementation(() => {}),
  );
});
afterEach(() => {
  for (const s of spies) {
    expect(s).not.toHaveBeenCalled();
    s.mockRestore();
  }
});

describe("listPayouts", () => {
  it("asks for one status and maps the rows in the given order", async () => {
    const payment = stub({
      listPayouts: vi.fn().mockResolvedValue({
        rows: [
          {
            payout: {
              id: "p1",
              sellerId: "s1",
              amount: 100000n,
              bankCode: "VCB",
              accountNumber: "0123456789",
              accountName: "NGUYEN VAN A",
              createdAt: Timestamp.fromDate(new Date("2026-12-01T17:30:00Z")),
            },
            sellerBalance: -50000n,
            canComplete: false,
            xuIncome: 1500000n,
            xuShareBps: 4560,
            needsReview: true,
          },
          {
            payout: { id: "p2", sellerId: "s2", amount: 1n },
            sellerBalance: 5n,
            canComplete: true,
          },
          { sellerBalance: 0n, canComplete: false },
        ],
        page: { nextCursor: "c1" },
      }),
    });
    const res = await listPayouts("PENDING", "c0");
    expect(payment.listPayouts).toHaveBeenCalledWith(
      {
        status: PayoutStatus.PENDING,
        page: { cursor: "c0", pageSize: 20 },
      },
      { timeoutMs: 5000 },
    );
    expect(res).toEqual({
      status: "ok",
      nextCursor: "c1",
      rows: [
        {
          id: "p1",
          sellerId: "s1",
          amount: 100000,
          bankCode: "VCB",
          accountNumber: "0123456789",
          accountName: "NGUYEN VAN A",
          createdAt: "2026-12-01T17:30:00.000Z",
          sellerBalance: -50000,
          canComplete: false,
          xuIncome: 1500000,
          xuSharePercent: 45.6,
          needsReview: true,
        },
        expect.objectContaining({
          id: "p2",
          createdAt: "",
          canComplete: true,
        }),
      ],
    });
  });

  it.each([
    ["COMPLETED", PayoutStatus.COMPLETED],
    ["REJECTED", PayoutStatus.REJECTED],
  ] as const)("sends the status %s", async (name, status) => {
    const payment = stub({
      listPayouts: vi.fn().mockResolvedValue({ rows: [] }),
    });
    expect(await listPayouts(name, "")).toEqual({
      status: "ok",
      rows: [],
      nextCursor: "",
    });
    expect(payment.listPayouts.mock.calls[0][0].status).toBe(status);
  });

  it.each([
    [Code.Unauthenticated, "unauthenticated"],
    [Code.PermissionDenied, "forbidden"],
    [Code.InvalidArgument, "unavailable"],
    [Code.Unavailable, "unavailable"],
  ])("maps code %s to %s", async (code, status) => {
    stub({
      listPayouts: vi.fn().mockRejectedValue(new ConnectError("x", code)),
    });
    expect(await listPayouts("PENDING", "")).toEqual({ status });
  });
});

describe("resolvePayout", () => {
  it("completes without a reason", async () => {
    const payment = stub({ resolvePayout: vi.fn().mockResolvedValue({}) });
    expect(await resolvePayout("p1", "COMPLETED", "")).toBe("ok");
    expect(payment.resolvePayout).toHaveBeenCalledTimes(1);
    expect(payment.resolvePayout).toHaveBeenCalledWith(
      { payoutId: "p1", outcome: PayoutOutcome.COMPLETED, reason: "" },
      { timeoutMs: 5000 },
    );
  });

  it.each(["COMPLETED", "REJECTED"] as const)(
    "reports a repeated %s as handled",
    async (outcome) => {
      stub({
        resolvePayout: vi.fn().mockResolvedValue({ alreadyResolved: true }),
      });
      expect(await resolvePayout("p1", outcome, "x")).toBe("handled");
    },
  );

  it("rejects with the reason", async () => {
    const payment = stub({ resolvePayout: vi.fn().mockResolvedValue({}) });
    expect(await resolvePayout("p1", "REJECTED", "Sai số")).toBe("ok");
    expect(payment.resolvePayout.mock.calls[0][0]).toEqual({
      payoutId: "p1",
      outcome: PayoutOutcome.REJECTED,
      reason: "Sai số",
    });
  });

  it.each([
    [refusal(Code.FailedPrecondition, "PAYOUT_NOT_PENDING"), "handled"],
    [refusal(Code.FailedPrecondition, "SELLER_BALANCE_SHORT"), "balance_short"],
    [refusal(Code.FailedPrecondition, "SELLER_BANNED"), "seller_banned"],
    [new ConnectError("x", Code.FailedPrecondition), "refused"],
    [new ConnectError("x", Code.InvalidArgument), "refused"],
    [new ConnectError("x", Code.NotFound), "not_found"],
    [new ConnectError("x", Code.Unauthenticated), "unauthenticated"],
    [new ConnectError("x", Code.PermissionDenied), "forbidden"],
    [new ConnectError("x", Code.Unavailable), "unavailable"],
    [new ConnectError("x", Code.DeadlineExceeded), "unknown"],
    [new ConnectError("x", Code.Internal), "unknown"],
    [new Error("socket closed"), "unknown"],
  ])("maps %s to %s", async (err, status) => {
    stub({ resolvePayout: vi.fn().mockRejectedValue(err) });
    expect(await resolvePayout("p1", "COMPLETED", "")).toBe(status);
  });
});
