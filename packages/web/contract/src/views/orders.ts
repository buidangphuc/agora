import { formatDateTime } from "../date-time";
import {
  CancelReason,
  type Order,
  type OrderItem,
  type OrderReturn,
  OrderStatus,
  ReturnKind,
  ReturnStatus,
  type Shipment,
  type ShipmentCheckpoint,
  ShipmentStatus,
  UndoMoneyState,
} from "../generated/platform/order/v1/order_pb";
import type { PaymentMethod } from "../generated/platform/payment/v1/payment_pb";
import { getPaymentMethodText } from "./payment";

export interface ViewOrderItem {
  id: string;
  listingId: string;
  variantId: string;
  title: string;
  variantName: string;
  quantity: number;
  unitPrice: number;
  imageUrl: string;
  bundleId: string;
  bundleDiscount: number;
}

export interface ViewOrder {
  id: string;
  buyerId: string;
  sellerId: string;
  status: OrderStatus;
  statusText: string;
  /** The money the buyer pays; `orderValue` adds the xu. */
  totalAmount: number;
  xuAmount: number;
  orderValue: number;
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
  directRefundedAmount?: number;
  recipientName: string;
  phone: string;
  addressFull: string;
  shipFromName: string;
  estimatedDeliveryAt: string;
  trackingNumber: string;
  items: ViewOrderItem[];
  createdAt: string;
  /** Empty = never paid online (e.g. cash on delivery). */
  paidAt: string;
  /** ISO-8601 deadlines/timestamps; empty = unset. */
  paymentDueAt: string;
  shipBy: string;
  shippedAt: string;
  deliveredAt?: string;
  completedAt: string;
  returnWindowEndsAt: string;
  autoCompleteAt: string;
  cancelReason: CancelReason;
}

export function isoTs(ts?: { seconds: bigint }): string {
  return ts ? new Date(Number(ts.seconds) * 1000).toISOString() : "";
}

export const ORDER_STATUS_TEXT: Record<OrderStatus, string> = {
  [OrderStatus.UNSPECIFIED]: "Không xác định",
  [OrderStatus.PENDING]: "Chờ xử lý",
  [OrderStatus.PAID]: "Đã thanh toán",
  [OrderStatus.SHIPPED]: "Đang giao hàng",
  [OrderStatus.COMPLETED]: "Đã hoàn thành",
  [OrderStatus.CANCELLED]: "Đã hủy",
};

export function orderStateText(o: {
  status: OrderStatus;
  deliveredAt?: string;
}): string {
  if (o.status === OrderStatus.SHIPPED && o.deliveredAt) return "Đã giao";
  return ORDER_STATUS_TEXT[o.status] ?? "Không xác định";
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
    bundleId: it.bundleId || "",
    bundleDiscount: Number(it.bundleDiscount) || 0,
  };
}

export function mapOrder(o: Order): ViewOrder {
  const addr = o.shippingAddress;
  let addressFull = "";
  if (addr) {
    const parts = [addr.street, addr.wardName, addr.provinceName].filter(
      Boolean,
    );
    addressFull = parts.join(", ");
  }

  let createdAt = "";
  if (o.createdAt) {
    createdAt = formatDateTime(Number(o.createdAt.seconds) * 1000);
  }

  const itemsSubtotal = Number(o.itemsSubtotal) || Number(o.totalAmount);
  const shippingFee = Number(o.shippingFee) || 0;
  const xuAmount = Number(o.xuAmount) || 0;

  return {
    id: o.id,
    buyerId: o.buyerId,
    sellerId: o.sellerId,
    status: o.status,
    statusText: orderStateText({
      status: o.status,
      deliveredAt: isoTs(o.deliveredAt),
    }),
    totalAmount: Number(o.totalAmount),
    xuAmount,
    orderValue: Number(o.totalAmount) + xuAmount,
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
    directRefundedAmount: Number(o.directRefundedAmount) || 0,
    recipientName: addr?.recipientName ?? "",
    phone: addr?.phone ?? "",
    addressFull,
    shipFromName: o.shipFromName,
    estimatedDeliveryAt: isoTs(o.estimatedDeliveryAt),
    trackingNumber: o.trackingNumber,
    items: o.items.map(mapOrderItem),
    createdAt,
    paidAt: o.paidAt ? formatDateTime(Number(o.paidAt.seconds) * 1000) : "",
    paymentDueAt: isoTs(o.paymentDueAt),
    shipBy: isoTs(o.shipBy),
    shippedAt: isoTs(o.shippedAt),
    deliveredAt: isoTs(o.deliveredAt),
    completedAt: isoTs(o.completedAt),
    returnWindowEndsAt: isoTs(o.returnWindowEndsAt),
    autoCompleteAt: isoTs(o.autoCompleteAt),
    cancelReason: o.cancelReason ?? CancelReason.UNSPECIFIED,
  };
}

export interface ViewShipmentCheckpoint {
  timestamp: string;
  location: string;
  description: string;
}

export interface ViewShipment {
  id: string;
  carrier: string;
  trackingCode: string;
  status: ShipmentStatus;
  statusText: string;
  checkpoints: ViewShipmentCheckpoint[];
}

export function fmtTs(ts?: { seconds: bigint }): string {
  if (!ts) return "";
  return formatDateTime(Number(ts.seconds) * 1000);
}

function getShipmentStatusText(s: ShipmentStatus): string {
  switch (s) {
    case ShipmentStatus.PENDING:
      return "Chờ lấy hàng";
    case ShipmentStatus.PICKED_UP:
      return "Đã lấy hàng";
    case ShipmentStatus.IN_TRANSIT:
      return "Đang vận chuyển";
    case ShipmentStatus.DELIVERED:
      return "Đã giao hàng";
    case ShipmentStatus.FAILED:
      return "Giao hàng thất bại";
    default:
      return "Chưa xác định";
  }
}

function mapCheckpoint(c: ShipmentCheckpoint): ViewShipmentCheckpoint {
  return {
    timestamp: fmtTs(c.timestamp),
    location: c.location,
    description: c.description,
  };
}

export function mapShipment(s: Shipment): ViewShipment {
  return {
    id: s.id,
    carrier: s.carrier,
    trackingCode: s.trackingCode,
    status: s.status,
    statusText: getShipmentStatusText(s.status),
    checkpoints: s.checkpoints.map(mapCheckpoint),
  };
}

export interface ViewOrderReturn {
  id: string;
  orderId: string;
  reason: string;
  refundAmount: number;
  status: ReturnStatus;
  statusText: string;
  kind: Exclude<ReturnKind, ReturnKind.UNSPECIFIED>;
  canEscalate: boolean;
  autoRefundAt: string;
  /** The parts of a return of an order never paid online; 0 for one paid online. */
  cashPart: number;
  xuPart: number;
  voucherPart: number;
  /** Empty until the parts are final. */
  valuedAt: string;
  /** UNSPECIFIED unless the refund of a cash return is decided. */
  moneyState: UndoMoneyState;
}

export function getReturnStatusText(s: ReturnStatus): string {
  switch (s) {
    case ReturnStatus.PENDING:
      return "Chờ duyệt";
    case ReturnStatus.APPROVED:
      return "Đã duyệt";
    case ReturnStatus.REJECTED:
      return "Đã từ chối";
    case ReturnStatus.REFUND_DECIDED:
      return "Đã chấp nhận hoàn tiền";
    case ReturnStatus.CLOSED:
      return "Đã đóng";
    default:
      return "Chưa xác định";
  }
}

export const RETURN_KIND_TEXT: Record<
  Exclude<ReturnKind, ReturnKind.UNSPECIFIED>,
  string
> = {
  [ReturnKind.GOODS]: "Trả hàng",
  [ReturnKind.REFUND_ONLY]: "Hoàn tiền thiện chí",
};

export function getReturnKindText(kind: ViewOrderReturn["kind"]): string {
  return Object.hasOwn(RETURN_KIND_TEXT, kind)
    ? RETURN_KIND_TEXT[kind]
    : "Chưa xác định";
}

export function getReturnReasonText(
  r: Pick<ViewOrderReturn, "kind" | "reason">,
): string {
  return r.kind === ReturnKind.REFUND_ONLY
    ? getReturnKindText(r.kind)
    : r.reason;
}

export type CashState = Exclude<
  UndoMoneyState,
  | UndoMoneyState.UNSPECIFIED
  | UndoMoneyState.NOTHING_TO_SEND
  | UndoMoneyState.TO_SEND
  | UndoMoneyState.NOT_COLLECTED
  | UndoMoneyState.ON_THE_WAY
  | UndoMoneyState.PAID
  | UndoMoneyState.STUCK
  | UndoMoneyState.PAID_BY_HAND
>;

export const BUYER_CASH_TEXT: Record<CashState, string> = {
  [UndoMoneyState.SELLER_OWES]: "Người bán cần trả bạn {tiền} tiền mặt",
  [UndoMoneyState.SELLER_SAYS_PAID]: "Người bán báo đã trả {tiền}",
  [UndoMoneyState.SELLER_OWES_RULED]: "Agora yêu cầu người bán trả bạn {tiền}",
  [UndoMoneyState.CASH_DONE]: "Đã xong khoản tiền mặt",
  [UndoMoneyState.CASH_CLOSED]: "Agora đã đóng khoản tiền mặt này",
};

export const SELLER_CASH_TEXT: Record<CashState, string> = {
  [UndoMoneyState.SELLER_OWES]:
    'Trả {tiền} tiền mặt cho người mua, rồi bấm "Đã trả"',
  [UndoMoneyState.SELLER_SAYS_PAID]: "Chờ người mua xác nhận",
  [UndoMoneyState.SELLER_OWES_RULED]:
    "Agora yêu cầu bạn trả {tiền} cho người mua",
  [UndoMoneyState.CASH_DONE]: "Đã xong khoản tiền mặt",
  [UndoMoneyState.CASH_CLOSED]: "Agora đã đóng khoản tiền mặt này",
};

export const STAFF_CASH_TEXT: Record<CashState, string> = {
  [UndoMoneyState.SELLER_OWES]: "Người bán chưa trả",
  [UndoMoneyState.SELLER_SAYS_PAID]: "Người bán báo đã trả",
  [UndoMoneyState.SELLER_OWES_RULED]: "Phải trả theo phán quyết",
  [UndoMoneyState.CASH_DONE]: "Đã xong",
  [UndoMoneyState.CASH_CLOSED]: "Agora đã đóng",
};

export function isCashState(state: UndoMoneyState): state is CashState {
  return Object.hasOwn(STAFF_CASH_TEXT, state);
}

export function getCashText(
  texts: Record<CashState, string>,
  state: UndoMoneyState,
  cash: number,
): string {
  if (!isCashState(state)) return "";
  return texts[state].replace("{tiền}", `${cash.toLocaleString("vi-VN")}₫`);
}

export function mapReturn(r: OrderReturn): ViewOrderReturn {
  return {
    id: r.id,
    orderId: r.orderId,
    reason: r.reason,
    refundAmount: Number(r.refundAmount),
    status: r.status,
    statusText: getReturnStatusText(r.status),
    kind: r.kind || ReturnKind.GOODS,
    canEscalate: r.canEscalate,
    autoRefundAt: isoTs(r.autoRefundAt),
    cashPart: Number(r.cashPart) || 0,
    xuPart: Number(r.xuPart) || 0,
    voucherPart: Number(r.voucherPart) || 0,
    valuedAt: isoTs(r.valuedAt),
    moneyState: r.moneyState ?? UndoMoneyState.UNSPECIFIED,
  };
}
