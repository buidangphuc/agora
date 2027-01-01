import { existsSync } from "node:fs";
import { join } from "node:path";
import {
  getRedirectStatusCodeFromError,
  getURLFromRedirectError,
} from "next/dist/client/components/redirect";
import { isRedirectError } from "next/dist/client/components/redirect-error";
import { beforeEach, describe, expect, it, vi } from "vitest";

const getShop = vi.hoisted(() => vi.fn());
const path = vi.hoisted(() => ({ value: null as string | null }));

vi.unmock("next/navigation");
vi.mock("next/headers", () => ({
  headers: async () => ({
    get: (name: string) => (name === "x-pathname" ? path.value : null),
  }),
}));
vi.mock("@/lib/gateway/shops", async (orig) => ({
  ...(await orig<typeof import("@/lib/gateway/shops")>()),
  getShop,
}));

import ShopLayout from "./layout";

const open = (id: string, query = "") => {
  path.value = `/shop/${id}${query}`;
  return ShopLayout({ children: "PAGE", params: Promise.resolve({ id }) });
};

const foundBy = (key: string) =>
  getShop.mockImplementation(async (by: Record<string, string>) =>
    by[key]
      ? { kind: "found", shop: { shopId: "sh1", ownerId: "s1" } }
      : { kind: "none" },
  );

async function target(page: Promise<unknown>): Promise<string> {
  const error = await page.catch((e) => e);
  if (!isRedirectError(error)) throw new Error(`no redirect: ${error}`);
  expect(getRedirectStatusCodeFromError(error)).toBe(307);
  return getURLFromRedirectError(error);
}

describe("shop layout", () => {
  beforeEach(() => vi.clearAllMocks());

  it("leads an owner id to the shop id and keeps the query", async () => {
    foundBy("ownerId");
    expect(await target(open("s1", "?sort=price_asc&a=1&a=2"))).toBe(
      "/shop/sh1?sort=price_asc&a=1&a=2",
    );
  });

  it("leads a slug to the shop id, also without the path header", async () => {
    foundBy("slug");
    expect(await target(open("tiem-an"))).toBe("/shop/sh1");
    const page = open("tiem-an");
    path.value = null;
    expect(await target(page)).toBe("/shop/sh1");
  });

  it("draws the page for a shop id, a seller without a shop and an outage", async () => {
    foundBy("shopId");
    await expect(open("sh1", "?sort=price_asc")).resolves.toBe("PAGE");
    getShop.mockResolvedValue({ kind: "none" });
    await expect(open("s1")).resolves.toBe("PAGE");
    getShop.mockResolvedValue({ kind: "unavailable" });
    await expect(open("s1")).resolves.toBe("PAGE");
  });

  it("no loading boundary above the layout sends a page before the redirect", () => {
    const app = join(__dirname, "../../..");
    expect(existsSync(join(__dirname, "loading.tsx"))).toBe(true);
    for (const dir of [".", "(shop)", "(shop)/shop"])
      expect(existsSync(join(app, dir, "loading.tsx")), dir).toBe(false);
  });
});
