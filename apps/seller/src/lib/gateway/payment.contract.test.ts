import { createRouterTransport } from "@connectrpc/connect";
import { expect, it, vi } from "vitest";

import { PaymentService } from "@fe-platform/contract/platform/payment/v1/payment_connect";
import {
  GetOrderSettlementResponse,
  GetOrderStatementResponse,
  WalletEntryStatus,
  WalletTransactionType,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";

const wire = vi.hoisted(() => ({ transport: {} as unknown }));

vi.mock("@connectrpc/connect-node", () => ({
  createConnectTransport: () => wire.transport,
}));
vi.mock("./session.js", () => ({ getToken: () => "test-token" }));

import { getOrderSettlement, getOrderStatement } from "./payment.js";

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

it("getOrderStatement reads a generated GetOrderStatementResponse", async () => {
  const orderIds: string[] = [];
  wire.transport = createRouterTransport(({ service }) => {
    service(PaymentService, {
      getOrderStatement: (req) => {
        orderIds.push(req.orderId);
        return new GetOrderStatementResponse({
          orderId: req.orderId,
          entries: [
            {
              id: "e1",
              sellerId: "s1",
              entryType: WalletTransactionType.ORDER_SETTLEMENT,
              entryStatus: WalletEntryStatus.COMPLETED,
              amount: 310000n,
              createdAt: { seconds: 1_799_200_800n },
              orderId: req.orderId,
            },
          ],
          totals: [
            {
              type: WalletTransactionType.ORDER_SETTLEMENT,
              amount: 310000n,
            },
          ],
          net: 310000n,
          commissionRateBps: 500,
          cash: { received: 300000n },
        });
      },
    });
  });

  await expect(getOrderStatement("o1")).resolves.toEqual({
    status: "ok",
    statement: {
      entries: [
        {
          id: "e1",
          sellerId: "s1",
          type: WalletTransactionType.ORDER_SETTLEMENT,
          status: WalletEntryStatus.COMPLETED,
          amount: 310000,
          createdAt: "6/1/2027",
          orderId: "o1",
        },
      ],
      totals: [
        { type: WalletTransactionType.ORDER_SETTLEMENT, amount: 310000 },
      ],
      net: 310000,
      commissionRatePercent: 5,
      xuCredited: 0,
      releasedAt: "",
      cash: { received: 300000, givenBack: 0 },
    },
  });
  expect(orderIds).toEqual(["o1"]);
});
