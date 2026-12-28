import "server-only";

import type { PartialMessage } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";

import type {
  CreateShopRequest,
  UpdateShopRequest,
} from "@fe-platform/contract/platform/shop/v1/shop_pb";
import {
  type ShopLookup,
  type ViewShop,
  mapShop,
} from "@fe-platform/contract/views/shops";

import { makeClients } from "./client.js";
import { getToken } from "./session.js";

function gateway() {
  return makeClients(getToken()).shop;
}

export async function getOwnShop(ownerId: string): Promise<ShopLookup> {
  try {
    const res = await gateway().getShop({
      by: { case: "ownerId", value: ownerId },
    });
    return res.shop
      ? { kind: "found", shop: mapShop(res.shop) }
      : { kind: "none" };
  } catch (err) {
    if (ConnectError.from(err).code === Code.NotFound) return { kind: "none" };
    console.warn("getShop failed", err);
    return { kind: "unavailable" };
  }
}

export async function createShop(
  input: PartialMessage<CreateShopRequest>,
): Promise<void> {
  await gateway().createShop(input);
}

export async function updateShop(
  input: PartialMessage<UpdateShopRequest>,
): Promise<{ version: number }> {
  const res = await gateway().updateShop(input);
  if (!res.shop) throw new Error("update shop failed");
  return { version: Number(res.shop.version) };
}

export async function closeShop(shopId: string): Promise<ViewShop> {
  const res = await gateway().closeShop({ shopId });
  if (!res.shop) throw new Error("close shop failed");
  return mapShop(res.shop);
}

export async function reopenShop(shopId: string): Promise<ViewShop> {
  const res = await gateway().reopenShop({ shopId });
  if (!res.shop) throw new Error("reopen shop failed");
  return mapShop(res.shop);
}

export async function getShopImageUploadUrl(
  shopId: string,
  contentType: string,
  sizeBytes: number,
): Promise<{ uploadUrl: string; imageKey: string }> {
  const res = await gateway().getShopImageUploadUrl({
    shopId,
    contentType,
    sizeBytes: BigInt(sizeBytes),
  });
  return { uploadUrl: res.uploadUrl, imageKey: res.imageKey };
}
