import { Code, ConnectError } from "@connectrpc/connect";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { ShopTheme } from "@fe-platform/contract/platform/shop/v1/shop_pb";

import { makeClients } from "./client.js";
import { getOwnShop } from "./shop-owner.js";

vi.mock("./client.js", () => ({ makeClients: vi.fn() }));
vi.mock("./session.js", () => ({ getToken: vi.fn(() => "test-token") }));

const getShop = vi.fn();

beforeEach(() => {
  vi.clearAllMocks();
  vi.spyOn(console, "warn").mockImplementation(() => {});
  vi.mocked(makeClients).mockReturnValue({ shop: { getShop } } as never);
});

describe("getOwnShop", () => {
  it("reads with the token of the owner and no anonymous retry", async () => {
    getShop.mockResolvedValue({
      shop: {
        shopId: "shop-1",
        ownerId: "u1",
        name: "A",
        wardCode: "00008",
        theme: ShopTheme.DARK,
        version: 3n,
      },
    });
    const res = await getOwnShop("u1");
    expect(makeClients).toHaveBeenCalledWith("test-token");
    expect(getShop).toHaveBeenCalledWith({
      by: { case: "ownerId", value: "u1" },
    });
    expect(res).toMatchObject({
      kind: "found",
      shop: { wardCode: "00008", theme: "dark", version: 3 },
    });
  });

  it("tells a seller without a shop from a shop that does not answer", async () => {
    getShop.mockRejectedValue(new ConnectError("none", Code.NotFound));
    expect(await getOwnShop("u1")).toEqual({ kind: "none" });
    getShop.mockRejectedValue(new ConnectError("down", Code.Unavailable));
    expect(await getOwnShop("u1")).toEqual({ kind: "unavailable" });
  });
});
