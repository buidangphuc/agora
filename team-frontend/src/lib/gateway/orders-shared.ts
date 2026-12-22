import "server-only";

import {
  CancelReason,
  type Order,
  type OrderItem,
  OrderStatus,
} from "@/generated/platform/order/v1/order_pb.js";
import type { PaymentMethod } from "@/generated/platform/payment/v1/payment_pb.js";
import { makeClients } from "./client.js";
import { getPaymentMethodText } from "./payment.js";
import { getToken } from "./session.js";

export function gateway() {
  return makeClients(getToken());
}

export interface ViewOrderItem {
  id: string;
  listingId: string;
  variantId: string;
  title: string;
  variantName: string;
  quantity: number;
  unitPrice: number;
  imageUrl: string;
}

export interface ViewOrder {
  id: string;
  buyerId: string;
  sellerId: string;
  status: OrderStatus;
  statusText: string;
  totalAmount: number;
  itemsSubtotal: number;
  shippingFee: number;
  paymentMethod: PaymentMethod;
  paymentMethodText: string;
  currency: string;
  discountAmount: number;
  voucherCode: string;
  checkoutId: string;
  platformVoucherCode: string;
  platformDiscountAmount: number;
  recipientName: string;
  phone: string;
  addressFull: string;
  trackingNumber: string;
  items: ViewOrderItem[];
  createdAt: string;
  /** Empty = never paid online (e.g. cash on delivery). */
  paidAt: string;
  /** ISO-8601 deadlines/timestamps; empty = unset. */
  paymentDueAt: string;
  shipBy: string;
  shippedAt: string;
  completedAt: string;
  returnWindowEndsAt: string;
  autoCompleteAt: string;
  cancelReason: CancelReason;
}

export function isoTs(ts?: { seconds: bigint }): string {
  return ts ? new Date(Number(ts.seconds) * 1000).toISOString() : "";
}

function getStatusText(s: OrderStatus): string {
  switch (s) {
    case OrderStatus.PENDING:
      return "Chờ xử lý";
    case OrderStatus.PAID:
      return "Đã thanh toán";
    case OrderStatus.SHIPPED:
      return "Đang giao hàng";
    case OrderStatus.COMPLETED:
      return "Đã hoàn thành";
    case OrderStatus.CANCELLED:
      return "Đã hủy";
    default:
      return "Không xác định";
  }
}

function mapOrderItem(it: OrderItem): ViewOrderItem {
  return {
    id: it.id,
    listingId: it.listingId,
    variantId: it.variantId,
    title: it.title,
    variantName: it.variantName,
    quantity: it.quantity,
    unitPrice: Number(it.unitPrice),
    imageUrl: it.imageUrl,
  };
}

export function mapOrder(o: Order): ViewOrder {
  const addr = o.shippingAddress;
  let addressFull = "";
  if (addr) {
    const parts = [addr.street, addr.ward, addr.district, addr.city].filter(
      Boolean,
    );
    addressFull = parts.join(", ");
  }

  let createdAt = "";
  if (o.createdAt) {
    createdAt = new Date(Number(o.createdAt.seconds) * 1000).toLocaleString(
      "vi-VN",
    );
  }

  const itemsSubtotal = Number(o.itemsSubtotal) || Number(o.totalAmount);
  const shippingFee = Number(o.shippingFee) || 0;

  return {
    id: o.id,
    buyerId: o.buyerId,
    sellerId: o.sellerId,
    status: o.status,
    statusText: getStatusText(o.status),
    totalAmount: Number(o.totalAmount),
    itemsSubtotal,
    shippingFee,
    paymentMethod: o.paymentMethod,
    paymentMethodText: getPaymentMethodText(o.paymentMethod),
    currency: o.currency || "VND",
    discountAmount: Number(o.discountAmount) || 0,
    voucherCode: o.voucherCode || "",
    checkoutId: o.checkoutId || "",
    platformVoucherCode: o.platformVoucherCode || "",
    platformDiscountAmount: Number(o.platformDiscountAmount) || 0,
    recipientName: addr?.recipientName ?? "",
    phone: addr?.phone ?? "",
    addressFull,
    trackingNumber: o.trackingNumber,
    items: o.items.map(mapOrderItem),
    createdAt,
    paidAt: o.paidAt
      ? new Date(Number(o.paidAt.seconds) * 1000).toLocaleString("vi-VN")
      : "",
    paymentDueAt: isoTs(o.paymentDueAt),
    shipBy: isoTs(o.shipBy),
    shippedAt: isoTs(o.shippedAt),
    completedAt: isoTs(o.completedAt),
    returnWindowEndsAt: isoTs(o.returnWindowEndsAt),
    autoCompleteAt: isoTs(o.autoCompleteAt),
    cancelReason: o.cancelReason ?? CancelReason.UNSPECIFIED,
  };
}
