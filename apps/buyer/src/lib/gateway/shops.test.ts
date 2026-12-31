import { Code, ConnectError } from "@connectrpc/connect";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { Province } from "@fe-platform/contract/platform/identity/v1/province_pb";
import {
  ShopStatus,
  ShopTheme,
} from "@fe-platform/contract/platform/shop/v1/shop_pb";
import { makeClients } from "./client.js";
import { batchGetShops, getShop, shopHref, shopLabel } from "./shops.js";

vi.mock("./client.js", () => ({ makeClients: vi.fn() }));
vi.mock("./session.js", () => ({
  getToken: vi.fn(() => "test-token"),
  SESSION_COOKIE: "session",
}));

function stubShop(rpcs: Record<string, ReturnType<typeof vi.fn>>) {
  vi.mocked(makeClients).mockReturnValue({ shop: rpcs } as never);
}

const summary = (ownerId: string, name: string) => ({
  shopId: `shop-${ownerId}`,
  ownerId,
  name,
  slug: ownerId,
});

beforeEach(() => {
  vi.clearAllMocks();
  vi.spyOn(console, "warn").mockImplementation(() => {});
});

describe("batchGetShops", () => {
  it("makes one call for two sellers and maps names", async () => {
    const batchGetShopsRpc = vi.fn().mockResolvedValue({
      shops: [summary("a", "Shop Alpha"), summary("b", "  ")],
    });
    stubShop({ batchGetShops: batchGetShopsRpc });
    const shops = await batchGetShops(["a", "b", "a", ""]);
    expect(batchGetShopsRpc).toHaveBeenCalledTimes(1);
    expect(batchGetShopsRpc).toHaveBeenCalledWith({ ownerIds: ["a", "b"] });
    expect([...shops]).toEqual([
      ["a", { shopId: "shop-a", name: "Shop Alpha" }],
      ["b", { shopId: "shop-b", name: "" }],
    ]);
  });

  it("sends at most 100 ids per call and none for no ids", async () => {
    const rpc = vi.fn().mockResolvedValue({ shops: [] });
    stubShop({ batchGetShops: rpc });
    await batchGetShops([]);
    expect(rpc).not.toHaveBeenCalled();
    await batchGetShops(Array.from({ length: 101 }, (_, i) => `s${i}`));
    expect(rpc.mock.calls.map(([r]) => r.ownerIds.length)).toEqual([100, 1]);
  });

  it("answers with labels when the look-up fails", async () => {
    stubShop({
      batchGetShops: vi.fn().mockRejectedValue(new Error("unavailable")),
    });
    const shops = await batchGetShops(["seller-abcdef"]);
    expect(shops.size).toBe(0);
    expect(shopLabel("seller-abcdef", shops.get("seller-abcdef")?.name)).toBe(
      "Shop #seller",
    );
  });
});

describe("getShop", () => {
  it("maps the shop and its theme", async () => {
    const rpc = vi.fn().mockResolvedValue({
      shop: {
        shopId: "sh1",
        ownerId: "o1",
        name: "Alpha",
        slug: "alpha",
        province: Province.HA_NOI,
        wardCode: "",
        tagline: "t",
        bannerUrl: "",
        theme: ShopTheme.FESTIVE,
        version: 3n,
        status: ShopStatus.ACTIVE,
      },
    });
    stubShop({ getShop: rpc });
    await expect(getShop({ slug: "alpha" })).resolves.toEqual({
      kind: "found",
      shop: {
        shopId: "sh1",
        ownerId: "o1",
        name: "Alpha",
        slug: "alpha",
        province: 1,
        wardCode: "",
        tagline: "t",
        bannerUrl: "",
        theme: "festive",
        version: 3,
        status: "active",
      },
    });
    expect(rpc).toHaveBeenCalledWith({ by: { case: "slug", value: "alpha" } });
  });

  it("tells no shop from no answer", async () => {
    stubShop({
      getShop: vi.fn().mockRejectedValue(new ConnectError("x", Code.NotFound)),
    });
    await expect(getShop({ ownerId: "o1" })).resolves.toEqual({ kind: "none" });
    stubShop({
      getShop: vi
        .fn()
        .mockRejectedValue(new ConnectError("x", Code.Unavailable)),
    });
    await expect(getShop({ shopId: "s1" })).resolves.toEqual({
      kind: "unavailable",
    });
  });
});

describe("shopHref", () => {
  it("uses the shop id when known, else the owner id", () => {
    expect(shopHref("owner", "sh1")).toBe("/shop/sh1");
    expect(shopHref("owner")).toBe("/shop/owner");
    expect(shopHref("owner", "")).toBe("/shop/owner");
  });
});
