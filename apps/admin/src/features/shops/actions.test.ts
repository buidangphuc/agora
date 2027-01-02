import { ShopSuspensionReason } from "@fe-platform/contract/platform/shop/v1/shop_pb";
import { revalidatePath } from "next/cache";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { getPrincipal } from "@/lib/gateway/session";
import { setShopSuspension } from "@/lib/gateway/shops";

import { setShopSuspensionAction } from "./actions";

vi.mock("next/cache", () => ({ revalidatePath: vi.fn() }));
vi.mock("@/lib/gateway/shops", () => ({ setShopSuspension: vi.fn() }));
vi.mock("@/lib/gateway/session", () => ({ getPrincipal: vi.fn() }));
vi.mock("@fe-platform/session/guest-guard", () => ({
  redirectGuestToLogin: vi.fn(() => {
    throw new Error("NEXT_REDIRECT");
  }),
}));

const OTHER = ShopSuspensionReason.OTHER;

const as = (...scopes: string[]) =>
  vi.mocked(getPrincipal).mockReturnValue({ id: "a1", name: "m", scopes });

beforeEach(() => {
  vi.clearAllMocks();
  as("shop.view", "shop.suspend");
});

describe("shop actions", () => {
  it("refuses a suspension without shop.suspend", async () => {
    as("shop.view", "admin");
    expect((await setShopSuspensionAction("s-1", true, OTHER, "x")).ok).toBe(
      false,
    );
    expect(setShopSuspension).not.toHaveBeenCalled();
  });

  it("asks for a reason of 1 to 500 characters to suspend", async () => {
    for (const reason of ["  ", "a".repeat(501)]) {
      expect(
        (await setShopSuspensionAction("s-1", true, OTHER, reason)).ok,
      ).toBe(false);
    }
    expect(setShopSuspension).not.toHaveBeenCalled();
  });

  it("sends the trimmed reason and reads the list again", async () => {
    vi.mocked(setShopSuspension).mockResolvedValue("ok");
    expect(
      await setShopSuspensionAction("s-1", true, OTHER, " hàng giả "),
    ).toEqual({
      ok: true,
      message: "Đã tạm dừng cửa hàng.",
    });
    expect(setShopSuspension).toHaveBeenCalledWith(
      "s-1",
      true,
      OTHER,
      "hàng giả",
    );
    expect(revalidatePath).toHaveBeenCalledWith("/admin/shops");
  });

  it("refuses a suspension without a code of the list", async () => {
    expect((await setShopSuspensionAction("s-1", true, 0, "x")).ok).toBe(false);
    expect(setShopSuspension).not.toHaveBeenCalled();
  });

  it("says that nothing changed when the audit fails", async () => {
    vi.mocked(setShopSuspension).mockResolvedValue("unavailable");
    const res = await setShopSuspensionAction("s-1", false, 0, "");
    expect(res).toEqual({
      ok: false,
      error:
        "Hệ thống cửa hàng hoặc nhật ký kiểm toán đang gián đoạn; cửa hàng không thay đổi.",
    });
  });
});
