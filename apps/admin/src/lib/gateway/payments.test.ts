import { Timestamp } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import {
  PaymentRefundSource,
  PaymentStatus,
  PaymentTransaction,
  WalletTransactionType,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { makeClients } from "./client";
import { getOrderStatement, getPayment, getSettlement } from "./payments";

vi.mock("./client", () => ({ makeClients: vi.fn() }));
vi.mock("./session", () => ({ getToken: () => "t" }));

const payment = vi.fn();
const settle = vi.fn();
const statement = vi.fn();

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(makeClients).mockReturnValue({
    payment: {
      getPayment: payment,
      getOrderSettlement: settle,
      getOrderStatement: statement,
    },
  } as never);
});

const fails = (code: Code) => new ConnectError("raw upstream", code);

describe("the payment calls of the admin app", () => {
  it("asks by the matching field and counts the remainder with the xu", async () => {
    payment.mockResolvedValue({
      transaction: new PaymentTransaction({
        id: "p-1",
        amount: 500n,
        xuAmount: 20n,
        refundedAmount: 100n,
        refundedXu: 5n,
        status: PaymentStatus.PARTIALLY_REFUNDED,
      }),
    });
    const found = await getPayment("order", "o-1");
    expect(payment).toHaveBeenLastCalledWith(
      { orderId: "o-1" },
      expect.anything(),
    );
    expect(found).toMatchObject({
      status: "ok",
      payment: { remainder: 415, refundable: true },
    });
    await getPayment("payment", "p-1");
    expect(payment).toHaveBeenLastCalledWith({ id: "p-1" }, expect.anything());
  });

  it.each([
    [Code.NotFound, "not_found"],
    [Code.InvalidArgument, "not_found"],
    [Code.PermissionDenied, "forbidden"],
    [Code.Unauthenticated, "unauthenticated"],
    [Code.Internal, "unavailable"],
  ])("maps a lookup failure %s", async (code, status) => {
    payment.mockRejectedValue(fails(code));
    expect(await getPayment("payment", "x")).toEqual({ status });
  });

  it("tells an unsettled order from a failure", async () => {
    settle.mockRejectedValue(fails(Code.NotFound));
    expect(await getSettlement("o-1")).toEqual({ status: "not_settled" });
    settle.mockRejectedValue(fails(Code.Unavailable));
    expect(await getSettlement("o-1")).toEqual({ status: "unavailable" });
  });

  it("names the reason of each refund from its source", async () => {
    payment.mockResolvedValue({
      transaction: new PaymentTransaction({
        id: "p-1",
        refunds: [
          PaymentRefundSource.SELLER_OR_ADMIN,
          PaymentRefundSource.RETURN,
          PaymentRefundSource.ORDER_CANCEL,
          PaymentRefundSource.UNSPECIFIED,
        ].map((source, i) => ({ id: `r-${i}`, source })),
      }),
    });
    const found = await getPayment("payment", "p-1");
    expect(
      found.status === "ok" ? found.payment.refunds.map((r) => r.source) : [],
    ).toEqual([
      PaymentRefundSource.SELLER_OR_ADMIN,
      PaymentRefundSource.RETURN,
      PaymentRefundSource.ORDER_CANCEL,
      PaymentRefundSource.UNSPECIFIED,
    ]);
  });
});

describe("getOrderStatement", () => {
  it("maps the statement with its other sellers", async () => {
    statement.mockResolvedValue({
      orderId: "o-1",
      sellerId: "s1",
      entries: [
        {
          id: "e1",
          entryType: WalletTransactionType.ORDER_SETTLEMENT,
          entryStatus: 0,
          amount: 100n,
          referenceId: "o-1",
          batchId: "sale:o-1",
          orderId: "o-1",
          batchAmount: 90n,
        },
      ],
      totals: [{ type: WalletTransactionType.ORDER_SETTLEMENT, amount: 100n }],
      net: 100n,
      commissionRateBps: 250,
      xuCredited: 3n,
      releasedAt: Timestamp.fromDate(new Date("2026-12-01T00:00:00Z")),
      cash: { received: 50n, givenBack: 5n },
      otherSellerIds: ["s2"],
    });
    expect(await getOrderStatement("o-1")).toEqual({
      status: "ok",
      statement: {
        orderId: "o-1",
        sellerId: "s1",
        entries: [
          expect.objectContaining({
            id: "e1",
            batchId: "sale:o-1",
            batchAmount: 90,
          }),
        ],
        totals: [{ type: WalletTransactionType.ORDER_SETTLEMENT, amount: 100 }],
        net: 100,
        commissionRatePercent: 2.5,
        xuCredited: 3,
        releasedAt: "2026-12-01T00:00:00.000Z",
        cash: { received: 50, givenBack: 5 },
        otherSellerIds: ["s2"],
      },
    });
    expect(statement).toHaveBeenCalledWith(
      { orderId: "o-1" },
      { timeoutMs: 5000 },
    );
  });

  it.each([
    [Code.NotFound, "not_found"],
    [Code.Unauthenticated, "unauthenticated"],
    [Code.PermissionDenied, "unavailable"],
    [Code.Internal, "unavailable"],
  ])("maps a failed statement %s", async (code, status) => {
    statement.mockRejectedValue(fails(code));
    expect(await getOrderStatement("o-1")).toEqual({ status });
  });
});
