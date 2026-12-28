import { revalidatePath } from "next/cache";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { forceCancelOrder, updateReturnStatus } from "@/lib/gateway/orders";
import { getPrincipal } from "@/lib/gateway/session";

import { decideReturnAction, forceCancelAction } from "./actions";

vi.mock("next/cache", () => ({ revalidatePath: vi.fn() }));
vi.mock("@/lib/gateway/orders", () => ({
  completeOrder: vi.fn(),
  createShipment: vi.fn(),
  forceCancelOrder: vi.fn(),
  updateReturnStatus: vi.fn(),
}));
vi.mock("@/lib/gateway/session", () => ({ getPrincipal: vi.fn() }));
vi.mock("@fe-platform/session/guest-guard", () => ({
  redirectGuestToLogin: vi.fn(() => {
    throw new Error("NEXT_REDIRECT");
  }),
}));

const as = (...scopes: string[]) =>
  vi.mocked(getPrincipal).mockReturnValue({ id: "a1", name: "m", scopes });

beforeEach(() => {
  vi.clearAllMocks();
  as("order.force_cancel", "return.decide");
});

describe("order actions", () => {
  it("reports a cancelled order whose stock release waits", async () => {
    vi.mocked(forceCancelOrder).mockResolvedValue({
      status: "ok",
      released: false,
    });
    expect(await forceCancelAction("o-1")).toEqual({
      ok: true,
      data: {
        message: "Đơn đã được hủy; tồn kho sẽ được hoàn trả sau.",
      },
    });
    expect(revalidatePath).toHaveBeenCalledWith("/admin/orders/o-1");
  });

  it("asks for the permission of the call", async () => {
    as("admin", "order.admin");
    expect((await forceCancelAction("o-1")).ok).toBe(false);
    expect((await decideReturnAction("r-1", "approve")).ok).toBe(false);
    expect(forceCancelOrder).not.toHaveBeenCalled();
    expect(updateReturnStatus).not.toHaveBeenCalled();
  });
});
