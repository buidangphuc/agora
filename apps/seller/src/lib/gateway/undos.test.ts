import { Code, ConnectError } from "@connectrpc/connect";
import {
  OrderUndo,
  UndoAction,
  UndoChannel,
  UndoStage,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { makeClients } from "./client.js";
import { listOrderUndos, quoteReturn } from "./undos.js";

vi.mock("./client.js", () => ({ makeClients: vi.fn() }));
vi.mock("./session.js", () => ({ getToken: vi.fn(() => "test-token") }));

const listRpc = vi.fn();
const quoteRpc = vi.fn();

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(makeClients).mockReturnValue({
    order: { listOrderUndos: listRpc, quoteUndo: quoteRpc },
  } as never);
});

describe("listOrderUndos", () => {
  it("maps the undos and the actions of the order", async () => {
    listRpc.mockResolvedValue({
      undos: [
        new OrderUndo({
          returnId: "r1",
          orderId: "o1",
          stage: UndoStage.UNDO_DONE,
          money: 5000n,
        }),
      ],
      orderActions: [UndoAction.REQUEST_RETURN],
    });
    await expect(listOrderUndos("o1")).resolves.toMatchObject({
      status: "ok",
      undos: [
        { key: "r1", orderId: "o1", stage: UndoStage.UNDO_DONE, money: 5000 },
      ],
      canRequestReturn: true,
      canCancel: false,
    });
    expect(listRpc).toHaveBeenCalledWith({ orderId: "o1" });

    listRpc.mockResolvedValue({
      undos: [],
      orderActions: [UndoAction.CANCEL_ORDER],
    });
    await expect(listOrderUndos("o1")).resolves.toMatchObject({
      canRequestReturn: false,
      canCancel: true,
    });
  });

  it.each([Code.Unavailable, Code.DeadlineExceeded, Code.PermissionDenied])(
    "a failed read with code %s is unavailable, not an empty list",
    async (code) => {
      listRpc.mockRejectedValue(new ConnectError("no", code));
      await expect(listOrderUndos("o1")).resolves.toEqual({
        status: "unavailable",
      });
    },
  );
});

describe("quoteReturn", () => {
  it("asks for the quote of the return and maps every amount", async () => {
    quoteRpc.mockResolvedValue({
      askedValue: 1n,
      money: 2n,
      xu: 3n,
      goodsValue: 4n,
      shippingValue: 5n,
      channel: UndoChannel.NONE,
      goodsLeft: 6n,
      shippingLeft: 7n,
      platformVoucher: 8n,
    });
    await expect(quoteReturn("o1", "r1")).resolves.toEqual({
      asked: 1,
      money: 2,
      xu: 3,
      goods: 4,
      shipping: 5,
      channel: UndoChannel.NONE,
      goodsLeft: 6,
      shippingLeft: 7,
      platformVoucher: 8,
    });
    expect(quoteRpc).toHaveBeenCalledWith({
      orderId: "o1",
      ask: { case: "returnId", value: "r1" },
    });
  });
});
