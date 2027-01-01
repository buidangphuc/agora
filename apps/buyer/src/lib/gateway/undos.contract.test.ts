import { Timestamp, proto3 } from "@bufbuild/protobuf";
import {
  Code,
  ConnectError,
  type ServiceImpl,
  createRouterTransport,
} from "@connectrpc/connect";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { orderErrorReason } from "@fe-platform/contract/order-errors";
import { OrderService } from "@fe-platform/contract/platform/order/v1/order_connect";
import {
  CreateReturnRequestResponse,
  ListOrderUndosResponse,
  QuoteUndoResponse,
  type QuoteUndoRequest,
  ReturnReason,
  UndoAction,
  UndoChannel,
  UndoStage,
} from "@fe-platform/contract/platform/order/v1/order_pb";

type Handlers = Partial<ServiceImpl<typeof OrderService>>;

const wire = vi.hoisted(() => ({ transport: {} as unknown }));

vi.mock("@connectrpc/connect-node", () => ({
  createConnectTransport: () => wire.transport,
}));
vi.mock("./session.js", () => ({ getToken: () => "test-token" }));

import {
  confirmCashReceived,
  createReturnRequest,
  listOrderUndos,
  quoteUndo,
} from "./undos.js";

const ErrorInfo = proto3.makeMessageType("google.rpc.ErrorInfo", [
  { no: 1, name: "reason", kind: "scalar", T: 9 },
  { no: 2, name: "domain", kind: "scalar", T: 9 },
]);

function serve(handlers: Handlers) {
  wire.transport = createRouterTransport(({ service }) => {
    service(OrderService, handlers);
  });
}

beforeEach(() => serve({}));

describe("the undos over the generated contract", () => {
  it("maps the list and what the order offers", async () => {
    const asked: string[] = [];
    serve({
      listOrderUndos: (req) => {
        asked.push(req.orderId);
        return new ListOrderUndosResponse({
          undos: [
            {
              returnId: "r1",
              orderId: "o1",
              stage: UndoStage.REFUND_SCHEDULED,
              money: 75290n,
              xu: 7106n,
              deadlineAt: Timestamp.fromDate(
                new Date("2026-12-26T03:00:00.000Z"),
              ),
              allowedActions: [UndoAction.DISPUTE],
            },
          ],
          orderActions: [UndoAction.REQUEST_RETURN],
        });
      },
    });
    const list = await listOrderUndos("o1");
    expect(asked).toEqual(["o1"]);
    expect(list).toMatchObject({
      status: "ok",
      canRequestReturn: true,
      canCancel: false,
      undos: [
        {
          key: "r1",
          money: 75290,
          xu: 7106,
          deadlineAt: "2026-12-26T03:00:00.000Z",
          actions: [UndoAction.DISPUTE],
        },
      ],
    });
  });

  it.each([Code.Unavailable, Code.DeadlineExceeded, Code.PermissionDenied])(
    "says that the list was not read on code %i",
    async (code) => {
      serve({
        listOrderUndos: () => {
          throw new ConnectError("down", code);
        },
      });
      await expect(listOrderUndos("o1")).resolves.toEqual({
        status: "unavailable",
      });
    },
  );

  it("asks for the quote of a return and of a cancel", async () => {
    const asked: QuoteUndoRequest[] = [];
    serve({
      quoteUndo: (req) => {
        asked.push(req);
        return new QuoteUndoResponse({
          askedValue: 82396n,
          goodsValue: 60000n,
          shippingValue: 22396n,
          money: 75290n,
          xu: 7106n,
          channel: UndoChannel.SELLER_CASH,
          goodsLeft: 60000n,
          shippingLeft: 22396n,
        });
      },
    });
    await expect(
      quoteUndo({ orderId: "o1", ask: "newReturn", amount: 50000 }),
    ).resolves.toEqual({
      asked: 82396,
      money: 75290,
      xu: 7106,
      goods: 60000,
      shipping: 22396,
      channel: UndoChannel.SELLER_CASH,
      goodsLeft: 60000,
      shippingLeft: 22396,
    });
    await quoteUndo({ orderId: "o1", ask: "cancel" });
    expect(asked.map((r) => r.toJson())).toEqual([
      { orderId: "o1", newReturn: { amount: "50000" } },
      { orderId: "o1", cancel: {} },
    ]);
  });

  it("sends a return with every field and hands a refusal on", async () => {
    const sent: unknown[] = [];
    serve({
      createReturnRequest: (req) => {
        sent.push(req.toJson());
        return new CreateReturnRequestResponse({ returnRequest: { id: "r1" } });
      },
    });
    await createReturnRequest(
      "o1",
      "Hàng lỗi",
      150000,
      ReturnReason.DEFECTIVE,
    );
    expect(sent).toEqual([
      {
        orderId: "o1",
        reason: "Hàng lỗi",
        refundAmount: "150000",
        reasonCode: "RETURN_REASON_DEFECTIVE",
      },
    ]);
    serve({
      createReturnRequest: () => {
        throw new ConnectError("text", Code.FailedPrecondition, undefined, [
          new ErrorInfo({ reason: "NOTHING_TO_RETURN", domain: "order" }),
        ]);
      },
    });
    const err = await createReturnRequest(
      "o1",
      "Hàng lỗi",
      1000,
      ReturnReason.DEFECTIVE,
    ).then(
      () => undefined,
      (e: unknown) => e,
    );
    expect(orderErrorReason(err)).toBe("NOTHING_TO_RETURN");
  });

  it("fails when the answer of an act holds no return", async () => {
    serve({
      createReturnRequest: () => new CreateReturnRequestResponse(),
      confirmCashReceived: () => ({}),
    });
    await expect(
      createReturnRequest("o1", "x", 1, ReturnReason.OTHER),
    ).rejects.toThrow("create return request failed");
    await expect(confirmCashReceived("r1")).rejects.toThrow(
      "confirm cash received failed",
    );
  });
});
