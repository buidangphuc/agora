"use server";

import { addToCartAction } from "@/features/cart/actions";
import { buyerOrderError } from "@/features/order/refusals";
import { errorText } from "@fe-platform/contract/views/refusals";

import { type ViewAssistantReply, shoppingAssistant } from "@/lib/gateway/ai";
import { makeClients } from "@/lib/gateway/client";
import { getListing } from "@/lib/gateway/listings";
import { getToken } from "@/lib/gateway/session";

export interface AssistantResult {
  ok: boolean;
  message: string;
  reply?: ViewAssistantReply;
}

/** Server Action: ask the AI shopping assistant through the gateway. */
export async function askAssistantAction(
  query: string,
  previousContext: string[] = [],
): Promise<AssistantResult> {
  const q = query.trim();
  if (!q) return { ok: false, message: "Nhập câu hỏi trước." };
  try {
    const reply = await shoppingAssistant(q, previousContext);
    return { ok: true, message: "", reply };
  } catch (err) {
    const msg = errorText(err, "buyer");
    return { ok: false, message: msg };
  }
}

export interface FeedbackResult {
  ok: boolean;
}

export async function recordAssistantFeedbackAction(
  requestId: string,
  helpful: boolean,
): Promise<FeedbackResult> {
  const token = getToken();
  if (!token) return { ok: false };
  try {
    await makeClients(token).feedback.recordAssistantFeedback({
      requestId,
      helpful,
    });
    return { ok: true };
  } catch {
    return { ok: false };
  }
}

export type BuyNowResult =
  | {
      ok: true;
      itemId: string;
      title: string;
      price: number;
      categoryId: string;
    }
  | { ok: false; guest: true }
  | { ok: false; openListing: true }
  | { ok: false; error: string };

export async function buyNowFromAssistantAction(
  listingId: string,
): Promise<BuyNowResult> {
  try {
    const listing = await getListing(listingId);
    if (!listing) return { ok: false, error: "Sản phẩm không còn được bán." };
    if ((listing.variants ?? []).length > 0 || listing.stock <= 0) {
      return { ok: false, openListing: true };
    }
    const res = await addToCartAction(listingId, undefined, 1);
    if (res.ok) {
      const itemId = res.data?.itemId;
      if (!itemId) {
        return { ok: false, error: "Không tìm thấy sản phẩm trong giỏ" };
      }
      const { title, price, categoryId } = listing;
      return { ok: true, itemId, title, price, categoryId };
    }
    if ("unauthenticated" in res) return { ok: false, guest: true };
    return { ok: false, error: res.error };
  } catch (err) {
    return { ok: false, error: buyerOrderError(err) };
  }
}
