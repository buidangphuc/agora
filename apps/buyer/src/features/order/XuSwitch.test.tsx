import type { ViewCheckoutXu } from "@/lib/gateway/orders";
import { setupUser } from "@/test/user";
import { violations } from "@fe-platform/ui/testing/axe";
import { render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { XuSwitch } from "./XuSwitch";
import { checkoutHref, resolveCheckout } from "./domain/checkoutParams";

const nav = vi.hoisted(() => ({
  replace: vi.fn(),
  query: "step=payment&addr=a1&pv=SAVE10",
}));
vi.mock("next/navigation", () => ({
  useRouter: () => ({ replace: nav.replace }),
  usePathname: () => "/checkout",
  useSearchParams: () => new URLSearchParams(nav.query),
}));

const xu = (over: Partial<ViewCheckoutXu> = {}): ViewCheckoutXu => ({
  available: true,
  balance: 35200,
  usable: 35200,
  amount: 0,
  firstPurchaseNeeded: false,
  ...over,
});

beforeEach(() => vi.clearAllMocks());

describe("XuSwitch", () => {
  it("shows the balance and what the switch takes off", async () => {
    const { container, rerender } = render(<XuSwitch xu={xu()} on={false} />);
    expect(screen.getByRole("checkbox", { name: /Dùng xu/ })).not.toBeChecked();
    expect(container).toHaveTextContent(
      "Bạn có 35.200 xu (1 xu = 1đ). Dùng 35.200 xu để giảm 35.200đ",
    );
    expect(await violations(container)).toEqual([]);
    rerender(<XuSwitch xu={xu({ usable: 20000 })} on={false} />);
    expect(container).toHaveTextContent(
      "Bạn có 35.200 xu (1 xu = 1đ). Dùng 20.000 xu để giảm 20.000đ",
    );
  });

  it.each([
    [
      "no xu",
      xu({ balance: 0, usable: 0 }),
      "Bạn chưa có xu. Điểm danh mỗi ngày hoặc mời bạn bè để nhận xu.",
    ],
    [
      "no first purchase",
      xu({ usable: 0, firstPurchaseNeeded: true }),
      "Bạn có 35.200 xu. Bạn dùng được xu sau khi hoàn thành một đơn hàng có trả bằng tiền.",
    ],
    [
      "promotion down",
      xu({ available: false, balance: 0, usable: 0 }),
      "Chưa đọc được số xu của bạn. Bạn vẫn đặt hàng được mà không dùng xu.",
    ],
    [
      "nothing left to pay",
      xu({ usable: 0 }),
      "Đơn này không còn số tiền nào để trả bằng xu.",
    ],
  ])("says why xu cannot be used: %s", (_name, view, text) => {
    render(<XuSwitch xu={view} on={false} />);
    expect(screen.queryByRole("checkbox")).toBeNull();
    expect(screen.getByText(text)).toBeInTheDocument();
  });

  it("keeps the choice in the URL", async () => {
    const user = setupUser();
    const { unmount } = render(<XuSwitch xu={xu()} on={false} />);
    await user.click(screen.getByRole("checkbox"));
    expect(nav.replace).toHaveBeenLastCalledWith(
      "/checkout?step=payment&addr=a1&pv=SAVE10&xu=1",
    );
    unmount();
    nav.query = "step=payment&addr=a1&xu=1";
    render(<XuSwitch xu={xu({ amount: 35200 })} on />);
    expect(screen.getByRole("checkbox")).toBeChecked();
    await user.click(screen.getByRole("checkbox"));
    expect(nav.replace).toHaveBeenLastCalledWith(
      "/checkout?step=payment&addr=a1",
    );

    const resolve = (raw: Record<string, string>) =>
      resolveCheckout(
        { addr: "a1", step: "confirm", ...raw },
        [{ id: "a1" }],
        [],
      );
    expect(resolve({ xu: "1" }).xu).toBe(true);
    expect(resolve({ xu: "0" }).xu).toBe(false);
    expect(resolve({}).xu).toBe(false);
    expect(checkoutHref(resolve({ xu: "1" }))).toContain("xu=1");
    expect(checkoutHref(resolve({}))).not.toContain("xu=");
  });
});
