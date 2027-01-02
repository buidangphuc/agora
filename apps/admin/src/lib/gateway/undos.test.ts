import { Timestamp } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { ErrorInfo } from "@fe-platform/contract/errors";
import {
  OrderUndo,
  UndoChannel,
  UndoQueue,
} from "@fe-platform/contract/platform/order/v1/order_pb";

import { makeClients } from "./client";
import {
  listOrderUndos,
  listUndoWork,
  quoteUndo,
  retryUndoBooking,
} from "./undos";

vi.mock("./client", () => ({ makeClients: vi.fn() }));
vi.mock("./session", () => ({ getToken: () => "t" }));

const order = {
  listOrderUndos: vi.fn(),
  quoteUndo: vi.fn(),
  retryUndoBooking: vi.fn(),
  listUndoWork: vi.fn(),
};

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(makeClients).mockReturnValue({ order } as never);
});

describe("the undo calls of the admin app", () => {
  it.each([Code.Unavailable, Code.DeadlineExceeded, Code.PermissionDenied])(
    "reads no list as an empty one: %s",
    async (code) => {
      order.listOrderUndos.mockRejectedValue(new ConnectError("x", code));
      expect(await listOrderUndos("o-1")).toEqual({ status: "unavailable" });
    },
  );

  it("maps the undos", async () => {
    order.listOrderUndos.mockResolvedValue({
      undos: [new OrderUndo({ undoId: "u-1", money: 5n })],
    });
    const res = await listOrderUndos("o-1");
    expect(res).toMatchObject({
      status: "ok",
      undos: [{ key: "u-1", money: 5 }],
    });
  });

  it("maps the count and the oldest time of each queue", async () => {
    const oldest = new Date("2026-12-23T00:00:00.000Z");
    order.listUndoWork.mockResolvedValue({
      items: [],
      counts: [
        {
          queue: UndoQueue.REFUSED,
          count: 2,
          oldestSince: Timestamp.fromDate(oldest),
        },
        { queue: UndoQueue.STUCK, count: 0 },
      ],
    });
    expect(await listUndoWork(UndoQueue.REFUSED, "")).toMatchObject({
      status: "ok",
      counts: [
        {
          queue: UndoQueue.REFUSED,
          count: 2,
          oldestSince: oldest.toISOString(),
        },
        { queue: UndoQueue.STUCK, count: 0, oldestSince: "" },
      ],
    });
  });

  it("asks the quote of a claim and of a goodwill refund", async () => {
    order.quoteUndo.mockResolvedValue({
      money: 7n,
      xu: 1n,
      channel: UndoChannel.SELLER_CASH,
    });
    expect(await quoteUndo({ orderId: "o-1", returnId: "r-1" })).toMatchObject({
      status: "ok",
      quote: { money: 7, xu: 1, channel: UndoChannel.SELLER_CASH },
    });
    expect(order.quoteUndo).toHaveBeenLastCalledWith(
      { orderId: "o-1", ask: { case: "returnId", value: "r-1" } },
      expect.anything(),
    );
    await quoteUndo({ orderId: "o-1", goods: 10, shipping: 2 });
    expect(order.quoteUndo).toHaveBeenLastCalledWith(
      {
        orderId: "o-1",
        ask: {
          case: "goodwill",
          value: { goodsAmount: 10n, shippingAmount: 2n },
        },
      },
      expect.anything(),
    );
  });

  it("reads what is left from a refused quote", async () => {
    order.quoteUndo.mockRejectedValue(
      new ConnectError("raw", Code.FailedPrecondition, undefined, [
        new ErrorInfo({
          reason: "REFUND_ABOVE_REST",
          domain: "order",
          metadata: { goods_left: "9", shipping_left: "3" },
        }),
      ]),
    );
    expect(await quoteUndo({ orderId: "o-1", goods: 10, shipping: 0 })).toEqual(
      {
        status: "refused",
        reason: "REFUND_ABOVE_REST",
        goodsLeft: 9,
        shippingLeft: 3,
        words: expect.any(String),
      },
    );
  });

  it("names an undo that cannot be asked again", async () => {
    order.retryUndoBooking.mockRejectedValue(
      new ConnectError("raw", Code.FailedPrecondition, undefined, [
        new ErrorInfo({ reason: "UNDO_NOT_REPEATABLE", domain: "order" }),
      ]),
    );
    expect(await retryUndoBooking("u-1")).toEqual({
      status: "not_repeatable",
      words: expect.any(String),
    });
  });
});
