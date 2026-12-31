import { beforeEach, describe, expect, it, vi } from "vitest";

import { OrderStatus } from "@fe-platform/contract/platform/order/v1/order_pb";

import { makeClients } from "./client";
import { handOverOrder } from "./orders";

vi.mock("./client", () => ({ makeClients: vi.fn() }));
vi.mock("./session", () => ({ getToken: () => "t" }));

const update = vi.fn();

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(makeClients).mockReturnValue({
    order: { updateOrderStatus: update },
  } as never);
});

describe("the order calls of the admin app", () => {
  it("hands over through UpdateOrderStatus without a code", async () => {
    update.mockResolvedValue({ order: { trackingNumber: "AGR1" } });
    expect(await handOverOrder("o-1")).toEqual({
      status: "ok",
      trackingNumber: "AGR1",
    });
    expect(update).toHaveBeenCalledWith(
      { id: "o-1", status: OrderStatus.SHIPPED },
      { timeoutMs: 5000 },
    );
  });
});
