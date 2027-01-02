"use server";

import { errorText } from "@fe-platform/contract/views/refusals";
import { revalidatePath } from "next/cache";

import { type ActionResult, fail, ok } from "@/lib/action-result";
import {
  type ViewCollection,
  addFavorite,
  addToCollection,
  createCollection,
  followSeller,
  listFavoriteIds,
  removeFavorite,
  unfollowSeller,
} from "@/lib/gateway/engagement";
import { type CheckInResult, checkIn } from "@/lib/gateway/xu";
import { SAVED_IDS_LIMIT, SAVED_IDS_PAGE_SIZE } from "./domain/savedIds";

export async function addFavoriteAction(id: string): Promise<void> {
  await addFavorite(id);
  revalidatePath(`/listing/${id}`);
  revalidatePath("/favorites");
}

export async function removeFavoriteAction(id: string): Promise<void> {
  await removeFavorite(id);
  revalidatePath(`/listing/${id}`);
  revalidatePath("/favorites");
}

export async function savedListingIdsAction(): Promise<string[]> {
  const ids: string[] = [];
  let cursor = "";
  do {
    const page = await listFavoriteIds(cursor, SAVED_IDS_PAGE_SIZE);
    ids.push(...page.ids);
    cursor = page.nextCursor;
  } while (cursor && ids.length < SAVED_IDS_LIMIT);
  return ids.slice(0, SAVED_IDS_LIMIT);
}

// ── Wishlist collections ────────────────────────────────────────────────────

export async function createCollectionAction(
  name: string,
): Promise<{ ok: boolean; collection?: ViewCollection; message?: string }> {
  if (!name.trim()) {
    return { ok: false, message: "Tên bộ sưu tập không được để trống." };
  }
  try {
    const collection = await createCollection(name);
    revalidatePath("/favorites");
    return { ok: true, collection };
  } catch (err) {
    return {
      ok: false,
      message: errorText(err, "buyer"),
    };
  }
}

/**
 * Create a collection from /favorites. Same gateway call as
 * createCollectionAction, with the `{ ok, error?, data? }` result shape; the
 * older action keeps its shape for the listing page's AddToCollectionButton.
 */
export async function createCollectionResultAction(
  name: string,
): Promise<ActionResult<ViewCollection>> {
  const trimmed = name.trim();
  if (!trimmed) return fail("Tên bộ sưu tập không được để trống.");
  try {
    const collection = await createCollection(trimmed);
    revalidatePath("/favorites");
    return ok(collection);
  } catch (err) {
    return fail(errorText(err, "buyer"));
  }
}

export async function addToCollectionAction(
  collectionId: string,
  listingId: string,
): Promise<{ ok: boolean; message?: string }> {
  try {
    await addToCollection(collectionId, listingId);
    revalidatePath("/favorites");
    revalidatePath(`/listing/${listingId}`);
    return { ok: true };
  } catch (err) {
    return {
      ok: false,
      message: errorText(err, "buyer"),
    };
  }
}

// ── Daily check-in ──────────────────────────────────────────────────────────

export async function checkInAction(): Promise<{
  ok: boolean;
  result?: CheckInResult;
  message?: string;
}> {
  try {
    const result = await checkIn();
    revalidatePath("/");
    revalidatePath("/account/xu");
    return { ok: true, result };
  } catch (err) {
    return {
      ok: false,
      message: errorText(err, "buyer"),
    };
  }
}

// ── Follow sellers ──────────────────────────────────────────────────────────

export async function followSellerAction(
  sellerId: string,
): Promise<{ ok: boolean; message?: string }> {
  try {
    await followSeller(sellerId);
    revalidatePath("/shop/[id]", "page");
    revalidatePath("/account/following");
    return { ok: true };
  } catch (err) {
    return {
      ok: false,
      message: errorText(err, "buyer"),
    };
  }
}

export async function unfollowSellerAction(
  sellerId: string,
): Promise<{ ok: boolean; message?: string }> {
  try {
    await unfollowSeller(sellerId);
    revalidatePath("/shop/[id]", "page");
    revalidatePath("/account/following");
    return { ok: true };
  } catch (err) {
    return {
      ok: false,
      message: errorText(err, "buyer"),
    };
  }
}
