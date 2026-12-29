import { Code, ConnectError } from "@connectrpc/connect";
import {
  PaymentStatus,
  PaymentTransaction,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { makeClients } from "./client";
import { getPayment, getSettlement, refundPayment } from "./payments";

vi.mock("./client", () => ({ makeClients: vi.fn() }));
vi.mock("./session", () => ({ getToken: () => "t" }));

const payment = vi.fn();
const settle = vi.fn();
const refund = vi.fn();

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(makeClients).mockReturnValue({
    payment: {
      getPayment: payment,
      getOrderSettlement: settle,
      refundPayment: refund,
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

  it.each([
    [Code.FailedPrecondition, "refused"],
    [Code.AlreadyExists, "conflict"],
    [Code.InvalidArgument, "invalid"],
    [Code.NotFound, "not_found"],
    [Code.PermissionDenied, "forbidden"],
    [Code.Unauthenticated, "unauthenticated"],
    [Code.Unavailable, "unavailable"],
    [Code.DeadlineExceeded, "unknown"],
  ])("maps a refund failure %s", async (code, status) => {
    refund.mockRejectedValue(fails(code));
    expect(await refundPayment("p-1", "id-1", 10, "r")).toBe(status);
    expect(refund).toHaveBeenLastCalledWith(
      { paymentId: "p-1", refundId: "id-1", amount: 10n, reason: "r" },
      expect.anything(),
    );
  });
});
