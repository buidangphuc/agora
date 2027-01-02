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
  type QuoteUndoRequest,
  QuoteUndoResponse,
  ReturnKind,
  ReturnStatus,
  UndoAction,
  UndoChannel,
  UndoKind,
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

  it.each([
    [ReturnKind.REFUND_ONLY, UndoStage.UNDO_DONE, true],
    [ReturnKind.REFUND_ONLY, UndoStage.RETURN_REJECTED, false],
    [ReturnKind.GOODS, UndoStage.UNDO_DONE, false],
  ])(
    "reads whether a claim without goods stands (kind %i, stage %i)",
    async (returnKind, stage, stands) => {
      serve({
        listOrderUndos: () =>
          new ListOrderUndosResponse({
            undos: [{ kind: UndoKind.RETURN, returnKind, stage }],
          }),
      });
      await expect(listOrderUndos("o1")).resolves.toMatchObject({
        claimedWithoutGoods: stands,
      });
    },
  );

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
          lines: [{ orderItemId: "i1", quantityLeft: 2 }],
          claimLimit: 60000n,
          goodsBlocked: true,
        });
      },
    });
    await expect(
      quoteUndo({
        orderId: "o1",
        ask: "newReturn",
        claim: { kind: "REFUND_ONLY", reason: "DEFECTIVE", amount: 50000 },
      }),
    ).resolves.toEqual({
      asked: 82396,
      money: 75290,
      xu: 7106,
      goods: 60000,
      shipping: 22396,
      channel: UndoChannel.SELLER_CASH,
      goodsLeft: 60000,
      shippingLeft: 22396,
      lines: [{ orderItemId: "i1", left: 2 }],
      claimLimit: 60000,
      goodsBlocked: true,
    });
    await quoteUndo({
      orderId: "o1",
      ask: "newReturn",
      claim: {
        kind: "GOODS",
        reason: "CHANGED_MIND",
        lines: [{ orderItemId: "i1", quantity: 1 }],
      },
    });
    await quoteUndo({ orderId: "o1", ask: "whatIsLeft" });
    await quoteUndo({ orderId: "o1", ask: "cancel" });
    expect(asked.map((r) => r.toJson())).toEqual([
      {
        orderId: "o1",
        newReturn: {
          amount: "50000",
          kind: "RETURN_KIND_REFUND_ONLY",
          reasonCode: "RETURN_REASON_DEFECTIVE",
        },
      },
      {
        orderId: "o1",
        newReturn: {
          kind: "RETURN_KIND_GOODS",
          reasonCode: "RETURN_REASON_CHANGED_MIND",
          lines: [{ orderItemId: "i1", quantity: 1 }],
        },
      },
      { orderId: "o1", newReturn: {} },
      { orderId: "o1", cancel: {} },
    ]);
  });

  it("sends a return with every field and hands a refusal on", async () => {
    const sent: unknown[] = [];
    serve({
      createReturnRequest: (req) => {
        sent.push(req.toJson());
        return new CreateReturnRequestResponse({
          returnRequest: { id: "r1", status: ReturnStatus.PENDING },
        });
      },
    });
    const claim = {
      kind: "REFUND_ONLY" as const,
      reason: "DEFECTIVE" as const,
      amount: 150000,
    };
    await expect(
      createReturnRequest("o1", claim, "Hàng lỗi", "k1"),
    ).resolves.toEqual({ repeated: false });
    await createReturnRequest(
      "o1",
      {
        kind: "GOODS",
        reason: "DEFECTIVE",
        lines: [{ orderItemId: "i1", quantity: 2 }],
      },
      "",
      "k2",
    );
    expect(sent).toEqual([
      {
        orderId: "o1",
        reason: "Hàng lỗi",
        refundAmount: "150000",
        reasonCode: "RETURN_REASON_DEFECTIVE",
        kind: "RETURN_KIND_REFUND_ONLY",
        requestKey: "k1",
      },
      {
        orderId: "o1",
        reasonCode: "RETURN_REASON_DEFECTIVE",
        kind: "RETURN_KIND_GOODS",
        lines: [{ orderItemId: "i1", quantity: 2 }],
        requestKey: "k2",
      },
    ]);
    serve({
      createReturnRequest: () => {
        throw new ConnectError("text", Code.FailedPrecondition, undefined, [
          new ErrorInfo({ reason: "NOTHING_TO_RETURN", domain: "order" }),
        ]);
      },
    });
    const err = await createReturnRequest("o1", claim, "Hàng lỗi", "k1").then(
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
      createReturnRequest(
        "o1",
        { kind: "REFUND_ONLY", reason: "OTHER", amount: 1 },
        "x",
        "k1",
      ),
    ).rejects.toThrow("create return request failed");
    await expect(confirmCashReceived("r1")).rejects.toThrow(
      "confirm cash received failed",
    );
  });
});
