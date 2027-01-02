import { SagaStepDetail } from "@fe-platform/contract/platform/order/v1/order_pb";
import { describe, expect, it, vi } from "vitest";

import { makeClients } from "@/lib/gateway/client";

import { getOrderSaga } from "./orders";

vi.mock("@/lib/gateway/client", () => ({ makeClients: vi.fn() }));
vi.mock("@/lib/gateway/session", () => ({ getToken: () => "token" }));

describe("getOrderSaga", () => {
  it("words the detail code of a step", async () => {
    vi.mocked(makeClients).mockReturnValue({
      order: {
        getSagaState: vi.fn().mockResolvedValue({
          steps: [{ detailCode: SagaStepDetail.STOCK_HELD }, { detailCode: 0 }],
        }),
      },
    } as never);
    const res = await getOrderSaga("o1");
    expect(res.status === "ok" && res.steps.map((s) => s.detail)).toEqual([
      "Đã giữ hàng",
      "",
    ]);
  });
});
