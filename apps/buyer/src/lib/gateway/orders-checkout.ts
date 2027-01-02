import "server-only";

import type { VoucherRefusal } from "@fe-platform/contract/platform/promotion/v1/voucher_refusal_pb";

import {
  type CheckoutGroupQuote,
  type CheckoutVoucherScope,
  CheckoutXuRefusal,
  type VoucherQuote,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import { PaymentMethod } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { type ViewOrder, gateway, isoTs, mapOrder } from "./orders-shared.js";

export async function calculateShippingFee(
  shipFromProvince: number,
  province: number,
  itemsSubtotal: number,
): Promise<{
  shippingFee: number;
  isFreeShipping: boolean;
  estimatedDeliveryAt: string | null;
  minFee?: number;
  maxFee?: number;
  freeShippingFrom?: number;
} | null> {
  try {
    const res = await gateway().order.calculateShippingFee(
      { shipFromProvince, province, itemsSubtotal: BigInt(itemsSubtotal) },
      { timeoutMs: 2000 },
    );
    return {
      shippingFee: Number(res.shippingFee),
      isFreeShipping: res.isFreeShipping,
      estimatedDeliveryAt: res.estimatedDeliveryAt
        ? isoTs(res.estimatedDeliveryAt)
        : null,
      minFee: Number(res.minFee),
      maxFee: Number(res.maxFee),
      freeShippingFrom: Number(res.freeShippingFrom),
    };
  } catch {
    return null;
  }
}

export interface ShopVoucherInput {
  sellerId: string;
  code: string;
}

export interface ConfirmedAddressInput {
  recipientName: string;
  phone: string;
  street: string;
  province: number;
  wardCode: string;
}

export interface CreateOrderOptions {
  shopVouchers?: ShopVoucherInput[];
  platformVoucherCode?: string;
  confirmedAddress?: ConfirmedAddressInput;
  xuAmount?: number;
  /** The total that the buyer was shown; another one is refused. */
  expectedTotal?: number;
}

export async function createOrder(
  addressId?: string,
  itemIds?: string[],
  paymentMethod?: PaymentMethod,
  idempotencyKey?: string,
  opts: CreateOrderOptions = {},
): Promise<ViewOrder[]> {
  const req = {
    addressId: addressId ?? "",
    itemIds: itemIds ?? [],
    paymentMethod: paymentMethod ?? PaymentMethod.COD,
    shopVouchers: opts.shopVouchers ?? [],
    platformVoucherCode: opts.platformVoucherCode ?? "",
    ...(opts.confirmedAddress
      ? { confirmedAddress: opts.confirmedAddress }
      : {}),
    ...(opts.xuAmount ? { xuAmount: BigInt(opts.xuAmount) } : {}),
    ...(opts.expectedTotal === undefined
      ? {}
      : { expectedTotalAmount: BigInt(opts.expectedTotal) }),
  };
  // One key per checkout attempt: the gateway forwards it to the order service, which
  // replays the same orders for a repeated key instead of placing a second set.
  const res = idempotencyKey
    ? await gateway().order.createOrder(req, {
        headers: { "Idempotency-Key": idempotencyKey },
      })
    : await gateway().order.createOrder(req);
  return res.orders.map(mapOrder);
}

export interface ViewCheckoutGroup {
  sellerId: string;
  itemIds: string[];
  itemsSubtotal: number;
  shippingFee: number;
  isFreeShipping: boolean;
  shopVoucherCode: string;
  shopDiscountAmount: number;
  platformDiscountAmount: number;
  xuAmount: number;
  totalAmount: number;
  estimatedDeliveryAt: string | null;
}

export interface ViewVoucherQuote {
  code: string;
  scope: CheckoutVoucherScope;
  sellerId: string;
  valid: boolean;
  refusal: VoucherRefusal;
  discountAmount: number;
  minSpend?: number;
}

export interface ViewCheckoutXu {
  /** False when the balance cannot be read now. */
  available: boolean;
  balance: number;
  usable: number;
  /** The xu that this quote uses. */
  amount: number;
  firstPurchaseNeeded: boolean;
}

export interface ViewCheckoutPreview {
  xu: ViewCheckoutXu;
  groups: ViewCheckoutGroup[];
  vouchers: ViewVoucherQuote[];
  itemsSubtotal: number;
  shippingFee: number;
  discountAmount: number;
  totalAmount: number;
  shippingQuoted: boolean;
  shippingAddress: {
    id: string;
    recipientName: string;
    phone: string;
    street: string;
    province: number;
    provinceName: string;
    wardCode: string;
    wardName: string;
  } | null;
}

export interface PreviewCheckoutInput {
  addressId?: string;
  itemIds: string[];
  shopVouchers?: ShopVoucherInput[];
  platformVoucherCode?: string;
  /** Use as many xu as fit. */
  useXu?: boolean;
}

const ALL_XU = BigInt(Number.MAX_SAFE_INTEGER);

function mapGroup(g: CheckoutGroupQuote): ViewCheckoutGroup {
  return {
    sellerId: g.sellerId,
    itemIds: g.itemIds,
    itemsSubtotal: Number(g.itemsSubtotal),
    shippingFee: Number(g.shippingFee),
    isFreeShipping: g.isFreeShipping,
    shopVoucherCode: g.shopVoucherCode,
    shopDiscountAmount: Number(g.shopDiscountAmount),
    platformDiscountAmount: Number(g.platformDiscountAmount),
    xuAmount: Number(g.xuAmount) || 0,
    totalAmount: Number(g.totalAmount),
    estimatedDeliveryAt: g.estimatedDeliveryAt
      ? isoTs(g.estimatedDeliveryAt)
      : null,
  };
}

function mapVoucherQuote(v: VoucherQuote): ViewVoucherQuote {
  return {
    code: v.code,
    scope: v.scope,
    sellerId: v.sellerId,
    valid: v.valid,
    refusal: v.refusal,
    discountAmount: Number(v.discountAmount),
    minSpend: Number(v.minSpend) || undefined,
  };
}

/** Server quote for the checkout selection. A failed call throws so the page
 * shows no total instead of a guessed one. */
export async function previewCheckout(
  input: PreviewCheckoutInput,
): Promise<ViewCheckoutPreview> {
  const res = await gateway().order.previewCheckout(
    {
      addressId: input.addressId ?? "",
      itemIds: input.itemIds,
      shopVouchers: input.shopVouchers ?? [],
      platformVoucherCode: input.platformVoucherCode ?? "",
      ...(input.useXu ? { xuAmount: ALL_XU } : {}),
    },
    { timeoutMs: 5000 },
  );
  const a = res.shippingAddress;
  return {
    groups: res.groups.map(mapGroup),
    vouchers: res.vouchers.map(mapVoucherQuote),
    itemsSubtotal: Number(res.itemsSubtotal),
    shippingFee: Number(res.shippingFee),
    discountAmount: Number(res.discountAmount),
    totalAmount: Number(res.totalAmount),
    shippingQuoted: res.shippingQuoted,
    xu: {
      available: res.xuAvailable ?? false,
      balance: Number(res.xuBalance) || 0,
      usable: Number(res.xuUsable) || 0,
      amount: Number(res.xuAmount) || 0,
      firstPurchaseNeeded:
        res.xuRefusal === CheckoutXuRefusal.FIRST_PURCHASE_NEEDED,
    },
    shippingAddress: a
      ? {
          id: a.id,
          recipientName: a.recipientName,
          phone: a.phone,
          street: a.street,
          province: a.province,
          provinceName: a.provinceName,
          wardCode: a.wardCode,
          wardName: a.wardName,
        }
      : null,
  };
}
