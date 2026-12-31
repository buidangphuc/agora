import { createRouterTransport } from "@connectrpc/connect";
import { expect, it, vi } from "vitest";

import { PaymentService } from "@fe-platform/contract/platform/payment/v1/payment_connect";
import { GetOrderSettlementResponse } from "@fe-platform/contract/platform/payment/v1/payment_pb";

const wire = vi.hoisted(() => ({ transport: {} as unknown }));

vi.mock("@connectrpc/connect-node", () => ({
  createConnectTransport: () => wire.transport,
}));
vi.mock("./session.js", () => ({ getToken: () => "test-token" }));

import { getOrderSettlement } from "./payment.js";

it("getOrderSettlement reads a generated GetOrderSettlementResponse", async () => {
  const orderIds: string[] = [];
  wire.transport = createRouterTransport(({ service }) => {
    service(PaymentService, {
      getOrderSettlement: (req) => {
        orderIds.push(req.orderId);
        return new GetOrderSettlementResponse({
          orderId: req.orderId,
          credited: 310000n,
          commission: 14000n,
          commissionReversed: 5600n,
          refundDeducted: 124000n,
          xuClawback: 20000n,
          net: 177600n,
          commissionRateBps: 500,
        });
      },
    });
  });

  await expect(getOrderSettlement("o1")).resolves.toEqual({
    credited: 310000,
    commission: 14000,
    commissionReversed: 5600,
    refundDeducted: 124000,
    xuClawback: 20000,
    platformVoucherClawback: 0,
    compensation: 0,
    net: 177600,
    commissionRatePercent: 5,
  });
  expect(orderIds).toEqual(["o1"]);
});
