import { Timestamp } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { read } from "./words";

import { ErrorInfo } from "@fe-platform/contract/errors";
import {
  PayoutFailure,
  PayoutOutcome,
  PayoutRejectReason,
  PayoutStatus,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";

import { makeClients } from "./client.js";
import {
  type PayoutDecision,
  findPayout,
  listPayouts,
  resolvePayout,
} from "./payouts.js";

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

const empty = {
  approvedAt: "",
  paidAt: "",
  transferCode: "",
  failure: PayoutFailure.UNSPECIFIED,
  rejectReason: PayoutRejectReason.UNSPECIFIED,
  accountErased: false,
  unclaimed: false,
};

describe("listPayouts", () => {
  it("asks for one status and maps every field of the rows in the given order", async () => {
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
              status: PayoutStatus.FAILED,
              createdAt: Timestamp.fromDate(new Date("2026-12-01T17:30:00Z")),
              approvedAt: Timestamp.fromDate(new Date("2026-12-02T01:00:00Z")),
              paidAt: Timestamp.fromDate(new Date("2026-12-02T02:00:00Z")),
              transferCode: "AGR0TEST0TEST01",
              failure: PayoutFailure.RETURNED_BY_BANK,
              rejectReason: PayoutRejectReason.OTHER,
              accountErased: true,
              unclaimed: true,
            },
            sellerBalance: -50000n,
            canApprove: false,
            moneyShort: true,
            sellerBanned: true,
            xuIncome: 1500000n,
            xuShareBps: 4560,
            needsReview: true,
          },
          {
            payout: {
              id: "p2",
              sellerId: "s2",
              amount: 1n,
              status: PayoutStatus.PENDING,
            },
            sellerBalance: 5n,
            canApprove: true,
          },
          { sellerBalance: 0n },
        ],
        page: { nextCursor: "c1" },
      }),
    });
    const res = await listPayouts({ status: "FAILED" }, "c0");
    expect(payment.listPayouts).toHaveBeenCalledWith(
      { status: PayoutStatus.FAILED, page: { cursor: "c0", pageSize: 20 } },
      { timeoutMs: 5000 },
    );
    expect(res).toEqual({
      status: "ok",
      nextCursor: "c1",
      rows: [
        {
          id: "p1",
          sellerId: "s1",
          status: "FAILED",
          amount: 100000,
          bankCode: "VCB",
          accountNumber: "0123456789",
          accountName: "NGUYEN VAN A",
          accountErased: true,
          createdAt: "2026-12-01T17:30:00.000Z",
          approvedAt: "2026-12-02T01:00:00.000Z",
          paidAt: "2026-12-02T02:00:00.000Z",
          transferCode: "AGR0TEST0TEST01",
          failure: PayoutFailure.RETURNED_BY_BANK,
          rejectReason: PayoutRejectReason.OTHER,
          unclaimed: true,
          sellerBalance: -50000,
          canApprove: false,
          moneyShort: true,
          sellerBanned: true,
          xuIncome: 1500000,
          xuSharePercent: 45.6,
          needsReview: true,
        },
        expect.objectContaining({
          ...empty,
          id: "p2",
          status: "PENDING",
          createdAt: "",
          canApprove: true,
          moneyShort: false,
          sellerBanned: false,
        }),
      ],
    });
  });

  it("reads a state that the app does not know as unspecified", async () => {
    stub({
      listPayouts: vi.fn().mockResolvedValue({
        rows: [{ payout: { id: "p1", amount: 1n, status: 99 } }],
      }),
    });
    const res = await listPayouts({ status: "PENDING" }, "");
    expect(res.status === "ok" && res.rows[0]?.status).toBe("UNSPECIFIED");
  });

  it.each(["PROCESSING", "COMPLETED", "REJECTED"] as const)(
    "sends the status %s",
    async (name) => {
      const payment = stub({
        listPayouts: vi.fn().mockResolvedValue({ rows: [] }),
      });
      expect(await listPayouts({ status: name }, "")).toEqual({
        status: "ok",
        rows: [],
        nextCursor: "",
      });
      expect(payment.listPayouts.mock.calls[0][0].status).toBe(
        PayoutStatus[name],
      );
    },
  );

  it("asks for the unclaimed money without a status", async () => {
    const payment = stub({
      listPayouts: vi.fn().mockResolvedValue({ rows: [] }),
    });
    await listPayouts({ unclaimed: true }, "c2");
    expect(payment.listPayouts.mock.calls[0][0]).toEqual({
      unclaimed: true,
      page: { cursor: "c2", pageSize: 20 },
    });
  });

  it("asks for a transfer code alone", async () => {
    const payment = stub({
      listPayouts: vi.fn().mockResolvedValue({ rows: [] }),
    });
    await findPayout("AGR0TEST0TEST01");
    expect(payment.listPayouts.mock.calls[0][0]).toEqual({
      transferCode: "AGR0TEST0TEST01",
      page: { cursor: "", pageSize: 20 },
    });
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
    expect(await listPayouts({ status: "PENDING" }, "")).toEqual({ status });
  });
});

const decisions: [PayoutDecision, Record<string, unknown>][] = [
  [
    { outcome: "APPROVED", releaseBanned: false },
    { outcome: PayoutOutcome.APPROVED },
  ],
  [
    { outcome: "APPROVED", releaseBanned: true },
    { outcome: PayoutOutcome.APPROVED, releaseBanned: true },
  ],
  [{ outcome: "COMPLETED" }, { outcome: PayoutOutcome.COMPLETED }],
  [
    { outcome: "FAILED", failure: PayoutFailure.NOT_SENT },
    { outcome: PayoutOutcome.FAILED, failure: PayoutFailure.NOT_SENT },
  ],
  [
    { outcome: "REJECTED", rejectReason: PayoutRejectReason.ON_REQUEST },
    {
      outcome: PayoutOutcome.REJECTED,
      rejectReason: PayoutRejectReason.ON_REQUEST,
    },
  ],
];

describe("resolvePayout", () => {
  it.each(decisions)("sends the decision %j", async (decision, want) => {
    const payment = stub({ resolvePayout: vi.fn().mockResolvedValue({}) });
    expect(await resolvePayout("p1", decision)).toBe("ok");
    expect(payment.resolvePayout).toHaveBeenCalledTimes(1);
    expect(payment.resolvePayout).toHaveBeenCalledWith(
      { payoutId: "p1", ...want },
      { timeoutMs: 5000 },
    );
  });

  it.each(decisions)("reports a repeated %s as handled", async (decision) => {
    stub({
      resolvePayout: vi.fn().mockResolvedValue({ alreadyResolved: true }),
    });
    expect(await resolvePayout("p1", decision)).toBe("handled");
  });

  it("names every refusal of a payout", async () => {
    const table = {
      PAYOUT_STATE_CHANGED: "changed",
      PAYOUT_MONEY_IS_BACK: "money_is_back",
      PAYOUT_ACCOUNT_ERASED: "account_erased",
      SELLER_BALANCE_SHORT: "balance_short",
      SELLER_BANNED: "seller_banned",
      PAYOUT_NOT_BOOKED: "not_booked",
      NEW: "refused",
    };
    for (const [reason, status] of Object.entries(table)) {
      stub({
        resolvePayout: vi
          .fn()
          .mockRejectedValue(refusal(Code.FailedPrecondition, reason)),
      });
      expect(
        read(await resolvePayout("p1", { outcome: "COMPLETED" })).status,
      ).toBe(status);
    }
  });

  it.each([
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
    expect(
      read(await resolvePayout("p1", { outcome: "COMPLETED" })).status,
    ).toBe(status);
  });
});
