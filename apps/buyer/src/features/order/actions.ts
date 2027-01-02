"use server";

import { Code, ConnectError } from "@connectrpc/connect";
import { NO_PERMISSION } from "@fe-platform/contract/views/access";
import { revalidatePath } from "next/cache";

import {
  type ActionResult,
  GENERIC_ERROR_MESSAGE,
  fail,
  ok,
} from "@/lib/action-result";
import { reorder } from "@/lib/gateway/cart";
import {
  type ConfirmedAddressInput,
  type ShopVoucherInput,
  type ViewOrder,
  cancelOrder,
  confirmReceipt,
  createOrder,
} from "@/lib/gateway/orders";
import {
  type ClaimContent,
  confirmCashReceived,
  createReturnRequest,
} from "@/lib/gateway/undos";
import {
  mayHaveArrived,
  orderErrorReason,
} from "@fe-platform/contract/order-errors";
import { PaymentMethod } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { findCancelReason } from "./domain/cancelReasons";
import { UNAVAILABLE_RETRY_MESSAGE } from "./domain/shippingCopy";
import { buyerOrderError, goneLine } from "./refusals";

export interface CheckoutData {
  orderIds: string[];
  /** Where the buyer goes next; the order list when unset. */
  nextUrl?: string;
}

const CHECKOUT_IN_PROGRESS =
  "Đơn hàng đang được xử lý, vui lòng thử lại sau giây lát.";

export interface CheckoutInput {
  addressId?: string;
  itemIds?: string[];
  paymentMethod?: PaymentMethod;
  shopVouchers?: ShopVoucherInput[];
  platformVoucherCode?: string;
  confirmedAddress?: ConfirmedAddressInput;
  xuAmount?: number;
  expectedTotal?: number;
  idempotencyKey?: string;
}

export type CheckoutResult =
  | { ok: true; data?: CheckoutData }
  | {
      ok: false;
      error: string;
      priceChanged?: boolean;
      addressChanged?: boolean;
      addressNotFound?: boolean;
      /** The xu or the total changed: load the preview again. */
      quoteChanged?: boolean;
      /** The cart line whose variant is gone. */
      goneItemId?: string;
    };

function nextPage(
  orders: Pick<ViewOrder, "id" | "paymentMethod">[],
  method?: PaymentMethod,
): string | undefined {
  const unpaid = orders.find(
    (o) => o.paymentMethod !== PaymentMethod.NOT_NEEDED,
  );
  if (unpaid)
    return method && method !== PaymentMethod.COD
      ? `/checkout/pay/${unpaid.id}`
      : undefined;
  return orders.length === 1
    ? `/account/orders/${orders[0]?.id}?success=1`
    : undefined;
}

export async function checkoutAction(
  input: CheckoutInput,
): Promise<CheckoutResult> {
  try {
    const orders = await createOrder(
      input.addressId,
      input.itemIds,
      input.paymentMethod,
      input.idempotencyKey,
      {
        shopVouchers: input.shopVouchers,
        platformVoucherCode: input.platformVoucherCode,
        confirmedAddress: input.confirmedAddress,
        xuAmount: input.xuAmount,
        expectedTotal: input.expectedTotal,
      },
    );

    const orderIds = orders.map((o) => o.id);
    return ok({ orderIds, nextUrl: nextPage(orders, input.paymentMethod) });
  } catch (err: unknown) {
    if (err instanceof ConnectError && err.code === Code.Aborted) {
      return fail(CHECKOUT_IN_PROGRESS);
    }
    if (err instanceof ConnectError && err.code === Code.Unavailable) {
      return fail(UNAVAILABLE_RETRY_MESSAGE);
    }
    const error = buyerOrderError(err);
    switch (orderErrorReason(err)) {
      case "PRICE_CHANGED":
        revalidatePath("/cart");
        revalidatePath("/checkout");
        return { ok: false, error, priceChanged: true };
      case "ADDRESS_CHANGED":
        revalidatePath("/checkout");
        return { ok: false, error, addressChanged: true };
      case "XU_SHORT":
      case "XU_AMOUNT_CHANGED":
      case "XU_FIRST_PURCHASE_NEEDED":
        revalidatePath("/checkout");
        return { ok: false, error, quoteChanged: true };
      case "ADDRESS_NOT_FOUND":
        return { ok: false, error, addressNotFound: true };
      default: {
        const goneItemId = goneLine(err);
        return goneItemId ? { ok: false, error, goneItemId } : fail(error);
      }
    }
  }
}

/** Revalidate the buyer list and the detail page of one order. */
function revalidateBuyerOrder(orderId: string) {
  revalidatePath("/account/orders");
  revalidatePath(`/account/orders/${orderId}`);
}

export async function cancelOrderAction(
  orderId: string,
  reason?: string,
): Promise<ActionResult> {
  const choice = findCancelReason(reason);
  if (!choice) return fail("Lý do hủy không hợp lệ.");
  try {
    await cancelOrder(orderId, "", choice.code);
    return ok();
  } catch (err: unknown) {
    return fail(buyerOrderError(err));
  } finally {
    revalidateBuyerOrder(orderId);
  }
}

const ORDER_ALREADY_COMPLETED = "Đơn hàng đã được hoàn thành.";

/** Buyer confirms a shipped order arrived; the order completes. */
export async function confirmReceiptAction(
  orderId: string,
): Promise<ActionResult> {
  try {
    await confirmReceipt(orderId);
    revalidateBuyerOrder(orderId);
    return ok();
  } catch (err: unknown) {
    // Auto-complete won the race: the order is no longer shipped.
    if (err instanceof ConnectError && err.code === Code.FailedPrecondition) {
      return fail(
        orderErrorReason(err) === "ORDER_NOT_DELIVERED"
          ? buyerOrderError(err)
          : ORDER_ALREADY_COMPLETED,
      );
    }
    return fail(buyerOrderError(err));
  }
}

/** Re-add all items of a past order back into the cart ("Mua lại"). */
export async function reorderAction(
  orderId: string,
): Promise<ActionResult<{ totalItems: number }>> {
  try {
    const cart = await reorder(orderId);
    revalidatePath("/cart");
    revalidateBuyerOrder(orderId);
    return ok({ totalItems: cart.totalItems });
  } catch (err: unknown) {
    return fail(buyerOrderError(err));
  }
}

export async function createReturnRequestAction(
  orderId: string,
  claim: ClaimContent,
  note: string,
  requestKey: string,
): Promise<
  { ok: true; repeated: boolean } | { ok: false; error: string; unknown?: true }
> {
  try {
    const { repeated } = await createReturnRequest(
      orderId,
      claim,
      note.trim(),
      requestKey,
    );
    return { ok: true, repeated };
  } catch (err: unknown) {
    const refusal = { ok: false as const, error: buyerOrderError(err) };
    return mayHaveArrived(err) ? { ...refusal, unknown: true } : refusal;
  } finally {
    revalidateBuyerOrder(orderId);
  }
}

export async function confirmCashReceivedAction(
  orderId: string,
  returnId: string,
): Promise<ActionResult> {
  try {
    await confirmCashReceived(returnId);
    return ok();
  } catch (err: unknown) {
    if (err instanceof ConnectError && err.code === Code.PermissionDenied) {
      return fail(NO_PERMISSION);
    }
    return fail(buyerOrderError(err));
  } finally {
    revalidateBuyerOrder(orderId);
  }
}
