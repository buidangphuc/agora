import type { ViewOrder } from "@/lib/gateway/orders";
import {
  CancelReason,
  OrderStatus,
  OrderUndo,
  UndoChannel,
  UndoKind,
  UndoStage,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import { PaymentMethod } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { ORDER_STATUS_TEXT } from "@fe-platform/contract/views/orders";
import { type ViewUndo, mapUndo } from "@fe-platform/contract/views/undos";

/** Test fixture: a return of order "o1" that waits for the seller. */
export function makeUndo(over: Partial<ViewUndo> = {}): ViewUndo {
  return {
    ...mapUndo(new OrderUndo()),
    key: "r1",
    returnId: "r1",
    orderId: "o1",
    kind: UndoKind.RETURN,
    stage: UndoStage.RETURN_WAITING_SELLER,
    channel: UndoChannel.PROVIDER,
    asked: 50000,
    money: 50000,
    openedAt: "2026-10-16T00:00:00.000Z",
    ...over,
  };
}

/** Test fixture: the answer of the list of undos. */
export function makeUndoList(
  undos: ViewUndo[] = [],
  over: { canRequestReturn?: boolean; canCancel?: boolean } = {},
) {
  return {
    status: "ok" as const,
    undos,
    canRequestReturn: false,
    canCancel: false,
    ...over,
  };
}

/** Test fixture: a buyer order with one item. */
export function makeOrder(
  id: string,
  status: OrderStatus = OrderStatus.PENDING,
  over: Partial<ViewOrder> = {},
): ViewOrder {
  return {
    id,
    buyerId: "b1",
    sellerId: "seller-abcdef-123",
    status,
    statusText: ORDER_STATUS_TEXT[status],
    totalAmount: 120000,
    xuAmount: 0,
    orderValue: 120000,
    itemsSubtotal: 100000,
    shippingFee: 20000,
    paymentMethod: PaymentMethod.COD,
    paymentMethodText: "Thanh toán khi nhận hàng",
    currency: "VND",
    discountAmount: 0,
    voucherCode: "",
    recipientName: "An",
    phone: "0900000000",
    addressFull: "1 Main, HCM",
    trackingNumber: "",
    shipFromName: "",
    estimatedDeliveryAt: "",
    createdAt: "01/09/2026",
    paidAt: "",
    paymentDueAt: "",
    shipBy: "",
    shippedAt: "",
    deliveredAt:
      status === OrderStatus.COMPLETED ? "2026-10-01T00:00:00.000Z" : "",
    completedAt: "",
    returnWindowEndsAt: "",
    autoCompleteAt: "",
    cancelReason: CancelReason.UNSPECIFIED,
    checkoutId: "",
    platformVoucherCode: "",
    platformDiscountAmount: 0,
    items: [
      {
        id: `${id}-it1`,
        listingId: "l1",
        variantId: "v1",
        title: "Áo thun",
        variantName: "Đỏ",
        quantity: 2,
        unitPrice: 50000,
        imageUrl: "a.png",
        bundleId: "",
        bundleDiscount: 0,
      },
    ],
    ...over,
  };
}
