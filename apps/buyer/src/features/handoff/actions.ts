"use server";

import { startHandoff } from "@fe-platform/session";

import { sellerEntryUrl } from "@/domain/apps";
import { buyerSession } from "@/lib/gateway/session-cookie";

import { buyerOrigin, sellerOrigin } from "./config";
import { mintHandoffCode } from "./mint";

export async function startSellerHandoff(next: string): Promise<string> {
  try {
    return await startHandoff(buyerSession, "seller", next, {
      mint: mintHandoffCode,
      origins: { buyer: buyerOrigin(), seller: sellerOrigin() },
    });
  } catch {
    return sellerEntryUrl(next);
  }
}
