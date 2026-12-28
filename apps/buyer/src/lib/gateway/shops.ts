import "server-only";

import { Code, ConnectError } from "@connectrpc/connect";

import {
  type ShopLookup,
  type ShopRef,
  mapShop,
} from "@fe-platform/contract/views/shops";
export {
  type ShopLookup,
  type ShopRef,
  type ViewShop,
  shopHref,
  shopLabel,
} from "@fe-platform/contract/views/shops";

import { makeClients } from "./client.js";
import { getToken } from "./session.js";

const BATCH_LIMIT = 100;

function gateway() {
  return makeClients(getToken(), { anonymousFallback: true }).shop;
}

export async function batchGetShops(
  ownerIds: Iterable<string>,
): Promise<Map<string, ShopRef>> {
  const shops = new Map<string, ShopRef>();
  const unique = [...new Set([...ownerIds].filter((id) => id !== ""))];
  for (let i = 0; i < unique.length; i += BATCH_LIMIT) {
    try {
      const res = await gateway().batchGetShops({
        ownerIds: unique.slice(i, i + BATCH_LIMIT),
      });
      for (const s of res.shops) {
        shops.set(s.ownerId, { shopId: s.shopId, name: s.name.trim() });
      }
    } catch (err) {
      console.warn("batchGetShops failed; using fallback labels", err);
    }
  }
  return shops;
}

export async function getShop(
  by: { shopId: string } | { ownerId: string } | { slug: string },
): Promise<ShopLookup> {
  const [key, value] = Object.entries(by)[0] as [
    "shopId" | "ownerId" | "slug",
    string,
  ];
  try {
    const res = await gateway().getShop({ by: { case: key, value } });
    return res.shop
      ? { kind: "found", shop: mapShop(res.shop) }
      : { kind: "none" };
  } catch (err) {
    const { code } = ConnectError.from(err);
    if (code === Code.NotFound || code === Code.InvalidArgument) {
      return { kind: "none" };
    }
    console.warn("getShop failed", err);
    return { kind: "unavailable" };
  }
}
