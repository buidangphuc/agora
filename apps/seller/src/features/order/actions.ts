"use server";

import { revalidatePath } from "next/cache";

import { type ActionResult, fail, ok } from "@/lib/action-result";
import { shipOrder } from "@/lib/gateway/orders";
import { getPrincipal } from "@/lib/gateway/session";

import { sellerOrderError, sellerShipRefusal } from "./refusals";

import {
  BULK_SHIP_MAX,
  NOT_ATTEMPTED_REASON,
  reasonForError,
  runPool,
} from "../seller/domain/bulkShip";

export async function shipOrderAction(
  orderId: string,
): Promise<ActionResult<{ trackingNumber: string }>> {
  try {
    const order = await shipOrder(orderId);
    revalidatePath("/seller/orders");
    revalidatePath(`/seller/orders/${orderId}`);
    return ok({ trackingNumber: order.trackingNumber });
  } catch (err: unknown) {
    return fail(sellerOrderError(err));
  }
}

export interface BulkShipRow {
  orderId: string;
  ok: boolean;
  error?: string;
}

export async function bulkShipOrdersAction(
  orderIds: string[],
): Promise<ActionResult<{ results: BulkShipRow[] }>> {
  const me = getPrincipal();
  if (!me) return fail("Bạn cần đăng nhập để gửi hàng.");
  if (!me.scopes.includes("listing.write")) {
    return fail("Bạn không có quyền gửi hàng.");
  }
  const distinct = new Set<string>();
  for (const raw of orderIds) {
    const id = (raw ?? "").trim();
    if (!id) return fail("Mã đơn không hợp lệ");
    distinct.add(id);
  }
  if (distinct.size === 0) return fail("Chưa chọn đơn nào");
  if (distinct.size > BULK_SHIP_MAX) return fail("Chọn tối đa 50 đơn");

  const ids = [...distinct];
  const pooled = await runPool(ids, async (id) => {
    try {
      await shipOrder(id);
      return { orderId: id, ok: true } as BulkShipRow;
    } catch (err: unknown) {
      return {
        orderId: id,
        ok: false,
        error: sellerShipRefusal(err) ?? reasonForError(err),
      } as BulkShipRow;
    }
  });
  const results = pooled.map((r, i) =>
    r.done
      ? r.value
      : { orderId: ids[i], ok: false, error: NOT_ATTEMPTED_REASON },
  );
  revalidatePath("/seller/orders");
  revalidatePath("/seller");
  return ok({ results });
}
