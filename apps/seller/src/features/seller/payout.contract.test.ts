import { Code, ConnectError, createRouterTransport } from "@connectrpc/connect";
import { expect, it, vi } from "vitest";

import { ErrorInfo } from "@fe-platform/contract/errors";
import { PaymentService } from "@fe-platform/contract/platform/payment/v1/payment_connect";
import type { RequestPayoutRequest } from "@fe-platform/contract/platform/payment/v1/payment_pb";

const wire = vi.hoisted(() => ({ transport: {} as unknown }));

vi.mock("@connectrpc/connect-node", () => ({
  createConnectTransport: () => wire.transport,
}));

import { requestPayoutAction } from "./actions";

it("requestPayout refusal", async () => {
  const requests: RequestPayoutRequest[] = [];
  wire.transport = createRouterTransport(({ service }) => {
    service(PaymentService, {
      requestPayout: (req) => {
        requests.push(req);
        throw new ConnectError(
          "seller verification required",
          Code.FailedPrecondition,
          undefined,
          [
            new ErrorInfo({
              reason: "SELLER_VERIFICATION_REQUIRED",
              domain: "payment",
            }),
          ],
        );
      },
    });
  });

  const result = await requestPayoutAction(
    "s1",
    {
      amount: 500000,
      bankCode: "VCB",
      accountNumber: "0123456789",
      accountName: "NGUYEN VAN A",
    },
    "key-1",
  );
  expect(result).toEqual({
    ok: false,
    error: "Cần xác minh danh tính để rút tiền.",
  });
  expect(JSON.stringify(result)).not.toContain("seller verification required");
  expect(requests.map((r) => r.toJson())).toEqual([
    {
      sellerId: "s1",
      amount: "500000",
      bankCode: "VCB",
      accountNumber: "0123456789",
      accountName: "NGUYEN VAN A",
      idempotencyKey: "key-1",
    },
  ]);
});

it("requestPayout to the account of an earlier payout", async () => {
  const requests: RequestPayoutRequest[] = [];
  wire.transport = createRouterTransport(({ service }) => {
    service(PaymentService, {
      requestPayout: (req) => {
        requests.push(req);
        throw new ConnectError("payout not found", Code.NotFound);
      },
    });
  });

  const result = await requestPayoutAction(
    "s1",
    { amount: 500000, fromPayoutId: "po-9" },
    "key-2",
  );
  expect(result).not.toHaveProperty("unanswered");
  expect(requests.map((r) => r.toJson())).toEqual([
    {
      sellerId: "s1",
      amount: "500000",
      accountOfPayoutId: "po-9",
      idempotencyKey: "key-2",
    },
  ]);
});
