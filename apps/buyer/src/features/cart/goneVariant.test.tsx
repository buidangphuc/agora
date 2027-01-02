import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { goneLine } from "@/features/order/refusals";
import { proto3 } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { CartGroups } from "./CartGroups";

vi.mock("./CartQuantityControl", () => ({ CartQuantityControl: () => null }));
vi.mock("./CartSelection", () => ({
  LineCheckbox: () => null,
  ShopCheckbox: () => null,
}));
vi.mock("@/lib/gateway/shops", () => ({
  shopHref: () => "/shop/s1",
  shopLabel: () => "Shop A",
}));

const ErrorInfo = proto3.makeMessageType("google.rpc.ErrorInfo", [
  { no: 1, name: "reason", kind: "scalar", T: 9 },
  { no: 2, name: "domain", kind: "scalar", T: 9 },
  { no: 3, name: "metadata", kind: "map", K: 9, V: { kind: "scalar", T: 9 } },
]);

const refusal = (reason: string) =>
  new ConnectError("refused", Code.InvalidArgument, undefined, [
    new ErrorInfo({
      domain: "order",
      reason,
      metadata: { cart_item_id: "i2" },
    }),
  ]);

const line = (id: string) => ({
  id,
  listingId: `l-${id}`,
  title: `Món ${id}`,
  imageUrl: "",
  unitPrice: 1000,
  quantity: 1,
  variantName: "",
  bundleId: "",
  bundleDiscount: 0,
});

describe("a cart line whose variant is gone", () => {
  it("is named by the refusal of order", () => {
    expect(goneLine(refusal("VARIANT_UNKNOWN"))).toBe("i2");
    expect(goneLine(refusal("VARIANT_REQUIRED"))).toBe("i2");
    expect(goneLine(refusal("PRICE_CHANGED"))).toBeUndefined();
  });

  it("is marked in the cart", () => {
    const items = [line("i1"), line("i2")];
    render(
      <CartGroups
        goneItemId="i2"
        groups={[
          {
            sellerId: "s1",
            sellerShopId: "",
            sellerDisplayName: "Shop A",
            items,
            combos: [],
          } as never,
        ]}
      />,
    );
    const marks = screen.getAllByTestId("cart-line-gone");
    expect(marks).toHaveLength(1);
    expect(marks[0]).toHaveTextContent("không còn bán");
  });
});
