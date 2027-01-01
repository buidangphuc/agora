import { Code, ConnectError } from "@connectrpc/connect";
import { beforeEach, describe, expect, it, vi } from "vitest";

import {
  MockPaymentOutcome,
  PaymentAttemptStatus,
  PaymentMethod,
  PaymentRefundSource,
  PaymentStatus,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";

import { makeClients } from "./client.js";
import {
  completeMockPayment,
  getPayment,
  getPaymentAttempt,
  listPaymentMethods,
  startPayment,
} from "./payment.js";

vi.mock("./client.js", () => ({ makeClients: vi.fn() }));
vi.mock("./session.js", () => ({
  getToken: vi.fn(() => "test-token"),
  SESSION_COOKIE: "session",
}));

function stubPayment<T extends Record<string, ReturnType<typeof vi.fn>>>(
  payment: T,
) {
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

  it("listPaymentMethods returns the methods of the server", async () => {
    stubPayment({
      listPaymentMethods: vi
        .fn()
        .mockResolvedValue({ methods: [PaymentMethod.COD] }),
    });
    await expect(listPaymentMethods()).resolves.toEqual([PaymentMethod.COD]);
  });

  it("listPaymentMethods returns null when the call fails", async () => {
    stubPayment({
      listPaymentMethods: vi.fn().mockRejectedValue(new Error("x")),
    });
    await expect(listPaymentMethods()).resolves.toBeNull();
  });

  const protoAttempt = {
    id: "a1",
    method: PaymentMethod.MOCK_MOMO,
    amount: 420000n,
    currency: "VND",
    status: PaymentAttemptStatus.STARTED,
    confirming: false,
    items: [
      {
        transactionId: "tx1",
        orderId: "o1",
        amount: 420000n,
        status: PaymentStatus.PENDING,
      },
    ],
  };

  it("startPayment sends the order ids and maps the attempt", async () => {
    const payment = stubPayment({
      startPayment: vi.fn().mockResolvedValue({
        attempt: protoAttempt,
        redirectUrl: "/checkout/pay/mock/a1",
      }),
    });
    await expect(startPayment(["o1"])).resolves.toEqual({
      attempt: {
        id: "a1",
        status: PaymentAttemptStatus.STARTED,
        methodText: "Ví điện tử (Demo)",
        amount: 420000,
        confirming: false,
        items: [
          { orderId: "o1", amount: 420000, status: PaymentStatus.PENDING },
        ],
      },
      redirectUrl: "/checkout/pay/mock/a1",
    });
    expect(payment.startPayment).toHaveBeenCalledWith({ orderIds: ["o1"] });
  });

  it("startPayment has no attempt when nothing is left to pay", async () => {
    stubPayment({
      startPayment: vi.fn().mockResolvedValue({ redirectUrl: "" }),
    });
    await expect(startPayment(["o1"])).resolves.toEqual({
      attempt: null,
      redirectUrl: "",
    });
  });

  it.each([Code.NotFound, Code.PermissionDenied])(
    "getPaymentAttempt hides an attempt that is not the buyer's (%s)",
    async (code) => {
      stubPayment({
        getPaymentAttempt: vi
          .fn()
          .mockRejectedValue(new ConnectError("x", code)),
      });
      await expect(getPaymentAttempt("a1")).resolves.toBeNull();
    },
  );

  it("getPaymentAttempt reports an outage", async () => {
    stubPayment({
      getPaymentAttempt: vi
        .fn()
        .mockRejectedValue(new ConnectError("down", Code.Unavailable)),
    });
    await expect(getPaymentAttempt("a1")).rejects.toThrow("down");
  });

  it("completeMockPayment sends the outcome", async () => {
    const payment = stubPayment({
      completeMockPayment: vi.fn().mockResolvedValue({}),
    });
    await completeMockPayment("a1", MockPaymentOutcome.FAILURE);
    expect(payment.completeMockPayment).toHaveBeenCalledWith({
      attemptId: "a1",
      outcome: MockPaymentOutcome.FAILURE,
    });
  });
});
