import { Code, ConnectError } from "@connectrpc/connect";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { ErrorInfo } from "@fe-platform/contract/errors";
import {
  GoodwillReason,
  UndoBearer,
  UndoChannel,
} from "@fe-platform/contract/platform/order/v1/order_pb";

import { makeClients } from "./client";
import { createGoodwillRefund } from "./orders";

vi.mock("./client", () => ({ makeClients: vi.fn() }));
vi.mock("./session", () => ({ getToken: () => "t" }));

const refund = vi.fn();

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(makeClients).mockReturnValue({
    order: { createGoodwillRefund: refund },
  } as never);
});

const fails = (
  code: Code,
  reason?: string,
  metadata: Record<string, string> = {},
) =>
  new ConnectError(
    "raw upstream",
    code,
    undefined,
    reason ? [new ErrorInfo({ reason, domain: "order", metadata })] : undefined,
  );

const LATE = GoodwillReason.LATE_DELIVERY;
const ask = () =>
  createGoodwillRefund("o-1", "id-1", 10, 20, LATE, "n", "seller");

describe("the goodwill refund call of the admin app", () => {
  it("sends the order, both amounts and the note", async () => {
    refund.mockResolvedValue({});
    expect(await ask()).toEqual({ status: "ok" });
    expect(refund).toHaveBeenLastCalledWith(
      {
        orderId: "o-1",
        refundId: "id-1",
        goodsAmount: 10n,
        shippingAmount: 20n,
        reasonCode: LATE,
        note: "n",
        borneBy: UndoBearer.SELLER,
      },
      expect.anything(),
    );
    await createGoodwillRefund("o-1", "id-1", 10, 20, LATE, "n", "agora");
    expect(refund).toHaveBeenLastCalledWith(
      expect.objectContaining({ borneBy: UndoBearer.AGORA }),
      expect.anything(),
    );
  });

  it("names the claim of a refund that the seller owes in cash", async () => {
    refund.mockResolvedValue({
      channel: UndoChannel.SELLER_CASH,
      returnId: "r-9",
      money: 20n,
    });
    expect(await ask()).toEqual({
      status: "ok",
      cash: { returnId: "r-9", money: 20 },
    });
    refund.mockResolvedValue({
      channel: UndoChannel.PROVIDER,
      returnId: "",
      money: 20n,
    });
    expect(await ask()).toEqual({ status: "ok" });
  });

  it("reads what is left from the refusal", async () => {
    refund.mockRejectedValue(
      fails(Code.FailedPrecondition, "REFUND_ABOVE_REST", {
        goods_left: "97000",
        shipping_left: "32000",
      }),
    );
    expect(await ask()).toEqual({
      status: "above_rest",
      goodsLeft: 97000,
      shippingLeft: 32000,
      words: expect.stringContaining("97.000"),
    });
  });

  it.each([
    [Code.FailedPrecondition, "CANCEL_ORDER_INSTEAD", "cancel_instead"],
    [Code.FailedPrecondition, "ORDER_NOT_REFUNDABLE", "not_refundable"],
    [Code.AlreadyExists, "REFUND_ID_TAKEN", "id_taken"],
    [Code.FailedPrecondition, undefined, "refused"],
    [Code.InvalidArgument, undefined, "invalid"],
    [Code.NotFound, undefined, "not_found"],
    [Code.PermissionDenied, undefined, "forbidden"],
    [Code.Unauthenticated, undefined, "unauthenticated"],
    [Code.Unavailable, undefined, "unavailable"],
    [Code.DeadlineExceeded, undefined, "unknown"],
  ])("maps a failure %s %s", async (code, reason, status) => {
    refund.mockRejectedValue(fails(code, reason));
    const { words, ...rest } = (await ask()) as {
      status: string;
      words?: string;
    };
    expect(rest).toEqual({ status });
    expect(words === undefined).toBe(reason === undefined);
  });
});
