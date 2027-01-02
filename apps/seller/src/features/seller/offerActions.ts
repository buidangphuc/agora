"use server";

import { Code, ConnectError } from "@connectrpc/connect";
import { errorText } from "@fe-platform/contract/views/refusals";
import { revalidatePath } from "next/cache";

import {
  type OfferChange,
  type OfferResultView,
  batchUpdateOffers,
} from "@/lib/gateway/listings-offers";
import { NO_ANSWER_MESSAGE } from "./domain/offerEdit";

export type OfferSaveResult =
  | { ok: true; results: OfferResultView[] }
  | { ok: false; error: string; unanswered?: true };

const REFUSALS = new Set([
  Code.InvalidArgument,
  Code.PermissionDenied,
  Code.Unauthenticated,
]);

/** Server Action: one save of the quick edit. `unanswered` = it may have been applied. */
export async function updateOffersAction(
  key: string,
  changes: OfferChange[],
): Promise<OfferSaveResult> {
  try {
    const results = await batchUpdateOffers(key, changes);
    revalidatePath("/seller");
    return { ok: true, results };
  } catch (err) {
    if (err instanceof ConnectError && REFUSALS.has(err.code)) {
      return { ok: false, error: errorText(err, "seller") };
    }
    return { ok: false, error: NO_ANSWER_MESSAGE, unanswered: true };
  }
}
