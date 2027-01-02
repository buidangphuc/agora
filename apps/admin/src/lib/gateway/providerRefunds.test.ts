import { Timestamp } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { read } from "./words";

import { ErrorInfo } from "@fe-platform/contract/errors";
import {
  ProviderRefundError,
  ProviderRefundResolution,
  ProviderRefundStatus,
  UnmatchedMoneyReason,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";

import { makeClients } from "./client.js";
import {
  listProviderRefunds,
  resolveProviderRefund,
} from "./providerRefunds.js";

vi.mock("./client.js", () => ({ makeClients: vi.fn() }));
vi.mock("./session.js", () => ({ getToken: vi.fn(() => "test-token") }));

function stub<T extends Record<string, ReturnType<typeof vi.fn>>>(payment: T) {
  vi.mocked(makeClients).mockReturnValue({ payment } as never);
  return payment;
}
const refusal = (reason: string) =>
  new ConnectError("x", Code.FailedPrecondition, undefined, [
    new ErrorInfo({ reason, domain: "payment" }),
  ]);

beforeEach(() => vi.clearAllMocks());

describe("listProviderRefunds", () => {
  it.each([
    ["failed", ProviderRefundStatus.FAILED, false],
    ["unmatched", ProviderRefundStatus.UNSPECIFIED, true],
    ["all", ProviderRefundStatus.UNSPECIFIED, false],
  ] as const)("asks for the filter %s", async (filter, status, only) => {
    const payment = stub({
      listProviderRefunds: vi.fn().mockResolvedValue({ refunds: [] }),
    });
    expect(await listProviderRefunds(filter, "c0")).toEqual({
      status: "ok",
      rows: [],
      nextCursor: "",
    });
    expect(payment.listProviderRefunds.mock.calls[0][0]).toEqual({
      status,
      unmatchedOnly: only,
      page: { cursor: "c0", pageSize: 20 },
    });
  });

  it("maps a row", async () => {
    stub({
      listProviderRefunds: vi.fn().mockResolvedValue({
        refunds: [
          {
            id: "r1",
            amount: 5000n,
            status: ProviderRefundStatus.FAILED,
            orderId: "o1",
            unmatchedReason: UnmatchedMoneyReason.UNSPECIFIED,
            providerTxnId: "T1",
            tries: 10,
            lastError: ProviderRefundError.REFUSED,
            paidByHand: false,
            note: "",
            bankReference: "FT1",
            createdAt: Timestamp.fromDate(new Date("2026-12-01T17:30:00Z")),
          },
        ],
        page: { nextCursor: "c1" },
      }),
    });
    expect(await listProviderRefunds("failed", "")).toMatchObject({
      nextCursor: "c1",
      rows: [
        {
          id: "r1",
          amount: 5000,
          createdAt: "2026-12-01T17:30:00.000Z",
          bankReference: "FT1",
        },
      ],
    });
  });

  it.each([
    [Code.Unauthenticated, "unauthenticated"],
    [Code.PermissionDenied, "forbidden"],
    [Code.Unavailable, "unavailable"],
    [Code.InvalidArgument, "unavailable"],
  ])("maps code %s to %s", async (code, status) => {
    stub({
      listProviderRefunds: vi
        .fn()
        .mockRejectedValue(new ConnectError("x", code)),
    });
    expect(await listProviderRefunds("failed", "")).toEqual({ status });
  });

  it("asks for the transfers of one order", async () => {
    const payment = {
      listProviderRefunds: vi.fn().mockResolvedValue({ refunds: [] }),
    };
    stub(payment);
    await listProviderRefunds("all", "", "o-1");
    expect(payment.listProviderRefunds.mock.calls[0][0]).toMatchObject({
      orderId: "o-1",
      status: ProviderRefundStatus.UNSPECIFIED,
    });
  });
});

describe("resolveProviderRefund", () => {
  it("sends the decision and the note", async () => {
    const payment = stub({
      resolveProviderRefund: vi.fn().mockResolvedValue({}),
    });
    expect(
      await resolveProviderRefund("r1", "PAID_BY_HAND", "CK 1", "FT1"),
    ).toBe("ok");
    expect(payment.resolveProviderRefund.mock.calls[0][0]).toEqual({
      id: "r1",
      resolution: ProviderRefundResolution.PAID_BY_HAND,
      note: "CK 1",
      bankReference: "FT1",
    });
  });

  it.each([
    [refusal("REFUND_NOT_FAILED"), "handled"],
    [refusal("REFUND_ALREADY_PAID"), "already_paid"],
    [refusal("NEW"), "refused"],
    [new ConnectError("x", Code.NotFound), "not_found"],
    [new ConnectError("x", Code.PermissionDenied), "forbidden"],
    [new ConnectError("x", Code.Unavailable), "unavailable"],
    [new ConnectError("x", Code.DeadlineExceeded), "unknown"],
    [new Error("socket closed"), "unknown"],
  ])("maps %s to %s", async (err, status) => {
    stub({ resolveProviderRefund: vi.fn().mockRejectedValue(err) });
    expect(
      read(await resolveProviderRefund("r1", "RETRY", "", "")).status,
    ).toBe(status);
  });
});
