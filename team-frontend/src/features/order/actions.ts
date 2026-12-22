"use server";

import { Code, ConnectError } from "@connectrpc/connect";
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
  type ViewOrderReturn,
  cancelOrder,
  confirmReceipt,
  createOrder,
  createReturnRequest,
} from "@/lib/gateway/orders";
import { processMockPayment } from "@/lib/gateway/payment";
import { orderErrorReason } from "@fe-platform/contract/order-errors";
import type { PaymentMethod } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { findCancelReason } from "./domain/cancelReasons";
import { UNAVAILABLE_RETRY_MESSAGE } from "./domain/shippingCopy";
import { buyerOrderError } from "./refusals";

export interface CheckoutData {
  orderIds: string[];
  paymentUrl?: string;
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
    };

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
      },
    );

    const orderIds = orders.map((o) => o.id);
    const online =
      orders.length > 0 && input.paymentMethod && input.paymentMethod !== 1;
    const paymentUrl = online ? `/checkout/pay/${orders[0].id}` : undefined;

    return ok({ orderIds, paymentUrl });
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
      case "ADDRESS_NOT_FOUND":
        return { ok: false, error, addressNotFound: true };
      default:
        return fail(error);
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
    await cancelOrder(orderId, choice.label, choice.code);
    revalidateBuyerOrder(orderId);
    return ok();
  } catch (err: unknown) {
    return fail(buyerOrderError(err));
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
      revalidateBuyerOrder(orderId);
      return fail(ORDER_ALREADY_COMPLETED);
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

export async function processMockPaymentAction(
  transactionId: string,
  simulateSuccess: boolean,
): Promise<ActionResult<{ message: string }>> {
  try {
    const res = await processMockPayment(transactionId, simulateSuccess);
    revalidatePath("/account/orders");
    return res.success
      ? ok({ message: res.message })
      : fail(res.message || "Thanh toán thất bại.");
  } catch {
    return fail(GENERIC_ERROR_MESSAGE);
  }
}

export async function createReturnRequestAction(
  orderId: string,
  reason: string,
  refundAmount: number,
): Promise<ActionResult<ViewOrderReturn>> {
  if (!reason.trim()) {
    return fail("Vui lòng nhập lý do trả hàng.");
  }
  if (!(refundAmount > 0)) {
    return fail("Số tiền hoàn phải lớn hơn 0.");
  }
  try {
    const returnRequest = await createReturnRequest(
      orderId,
      reason.trim(),
      refundAmount,
    );
    revalidateBuyerOrder(orderId);
    return ok(returnRequest);
  } catch (err: unknown) {
    return fail(buyerOrderError(err));
  }
}
