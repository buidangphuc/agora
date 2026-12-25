import { within } from "@testing-library/react";
import { expect, it, vi } from "vitest";

import { getCart } from "@/lib/gateway/cart";
import { renderComplete } from "@/test/serverRender";
import { ConsumerShell } from "./ConsumerShell";

vi.mock("next/navigation", () => ({
  useRouter: () => ({ push: vi.fn(), refresh: vi.fn() }),
  usePathname: () => "/",
  useSearchParams: () => new URLSearchParams(),
}));
vi.mock("@/lib/gateway/cart", () => ({ getCart: vi.fn() }));
vi.mock("@/lib/gateway/session", () => ({ getPrincipal: () => null }));
vi.mock("@/features/auth/actions", () => ({ logoutAction: vi.fn() }));
vi.mock("@/features/legal/LegalReacceptance", () => ({
  LegalReacceptance: () => null,
}));

async function cartLink(totalItems: number) {
  vi.mocked(getCart).mockResolvedValue({
    userId: "",
    items: [],
    subtotal: 0,
    totalItems,
    bundleDiscountTotal: 0,
  });
  const body = await renderComplete(
    await ConsumerShell({ children: <p>Trang</p> }),
  );
  return within(within(body).getByRole("banner")).getByRole("link", {
    name: /Giỏ hàng/,
  });
}

it("the cart link shows the cart's item count", async () => {
  const link = await cartLink(2);
  expect(link).toHaveAttribute("href", "/cart");
  expect(within(link).getByText("2")).toBeInTheDocument();
});

it("the cart link shows no count for an empty cart", async () => {
  expect(within(await cartLink(0)).queryByText(/^\d+$/)).toBeNull();
});
