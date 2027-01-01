import { Timestamp } from "@bufbuild/protobuf";
import { afterEach, describe, expect, it, vi } from "vitest";

import {
  CancelReason,
  Order,
  OrderReturn,
  OrderStatus,
  ReturnKind,
  ReturnStatus,
} from "../generated/platform/order/v1/order_pb";
import { PaymentMethod } from "../generated/platform/payment/v1/payment_pb";
import {
  getReturnStatusText,
  mapOrder,
  mapReturn,
  orderStateText,
} from "./orders";

const at = (sec: number) => new Timestamp({ seconds: BigInt(sec) });

const order = (over: ConstructorParameters<typeof Order>[0] = {}) =>
  new Order({
    id: "o1",
    buyerId: "b1",
    sellerId: "s1",
    status: OrderStatus.PENDING,
    totalAmount: 120000n,
    itemsSubtotal: 100000n,
    shippingFee: 20000n,
    paymentMethod: PaymentMethod.COD,
    trackingNumber: "TRK1",
    shippingAddress: {
      recipientName: "A",
      phone: "090",
      street: "1 Main",
      province: 79,
      provinceName: "HCM",
      wardCode: "26740",
      wardName: "W",
    },
    items: [{ id: "it1", quantity: 2, unitPrice: 50000n }],
    createdAt: at(1_700_000_000),
    ...over,
  });

afterEach(() => vi.unstubAllEnvs());

describe("order view", () => {
  it("maps amounts, the address and the default currency", () => {
    expect(mapOrder(order())).toMatchObject({
      status: OrderStatus.PENDING,
      totalAmount: 120000,
      itemsSubtotal: 100000,
      shippingFee: 20000,
      currency: "VND",
      addressFull: "1 Main, W, HCM",
      items: [{ id: "it1", quantity: 2, unitPrice: 50000 }],
    });
  });

  it("names an order status it does not know", () => {
    for (const status of [OrderStatus.UNSPECIFIED, 99 as OrderStatus]) {
      expect(orderStateText(mapOrder(order({ status })))).toBe(
        "Không xác định",
      );
    }
  });

  it("a delivered order reads Đã giao", () => {
    const shipped = order({ status: OrderStatus.SHIPPED });
    expect(orderStateText(mapOrder(shipped))).toBe("Đang giao hàng");
    const delivered = order({
      status: OrderStatus.SHIPPED,
      deliveredAt: at(1_700_000_000),
    });
    expect(orderStateText(mapOrder(delivered))).toBe("Đã giao");
    const completed = order({
      status: OrderStatus.COMPLETED,
      deliveredAt: at(1_700_000_000),
    });
    expect(orderStateText(mapOrder(completed))).toBe("Đã hoàn thành");
  });

  it("reads the state of an order in English", () => {
    const delivered = order({
      status: OrderStatus.SHIPPED,
      deliveredAt: at(1_700_000_000),
    });
    expect(orderStateText(mapOrder(delivered), "en")).toBe("Delivered");
    const paid = order({ status: OrderStatus.PAID });
    expect(orderStateText(mapOrder(paid), "en")).toBe("Paid");
  });

  it("maps the xu of an order and its value", () => {
    expect(mapOrder(order())).toMatchObject({
      xuAmount: 0,
      orderValue: 120000,
    });
    const free = order({
      totalAmount: 0n,
      xuAmount: 120000n,
      paymentMethod: PaymentMethod.NOT_NEEDED,
    });
    expect(mapOrder(free)).toMatchObject({
      totalAmount: 0,
      xuAmount: 120000,
      orderValue: 120000,
    });
  });

  it("joins the address with the names of its units", () => {
    const shippingAddress = {
      street: "1 Phan Đình Phùng",
      province: 1,
      provinceName: "Hà Nội",
      wardCode: "00004",
      wardName: "Phường Ba Đình",
    };
    expect(mapOrder(order({ shippingAddress })).addressFull).toBe(
      "1 Phan Đình Phùng, Phường Ba Đình, Hà Nội",
    );
  });

  it("Order lifecycle: ViewOrder deadlines are ISO strings, empty when unset", () => {
    const bare = mapOrder(order());
    for (const k of [
      "paymentDueAt",
      "shipBy",
      "shippedAt",
      "deliveredAt",
      "completedAt",
      "returnWindowEndsAt",
      "autoCompleteAt",
    ] as const) {
      expect(bare[k]).toBe("");
    }
    expect(bare.cancelReason).toBe(CancelReason.UNSPECIFIED);

    const full = mapOrder(
      order({
        paymentDueAt: at(1_700_000_000),
        shipBy: at(1_700_000_100),
        shippedAt: at(1_700_000_200),
        deliveredAt: at(1_700_000_250),
        completedAt: at(1_700_000_300),
        returnWindowEndsAt: at(1_700_000_400),
        autoCompleteAt: at(1_700_000_500),
        cancelReason: CancelReason.PAYMENT_EXPIRED,
      }),
    );
    expect(full).toMatchObject({
      paymentDueAt: "2023-11-14T22:13:20.000Z",
      shipBy: "2023-11-14T22:15:00.000Z",
      shippedAt: "2023-11-14T22:16:40.000Z",
      deliveredAt: "2023-11-14T22:17:30.000Z",
      completedAt: "2023-11-14T22:18:20.000Z",
      returnWindowEndsAt: "2023-11-14T22:20:00.000Z",
      autoCompleteAt: "2023-11-14T22:21:40.000Z",
      cancelReason: CancelReason.PAYMENT_EXPIRED,
    });
  });

  it("getOrder shows placement and payment times in Vietnam time on a UTC host", () => {
    vi.stubEnv("TZ", "UTC");
    const placed = at(Date.UTC(2026, 0, 1, 18, 30) / 1000);
    const view = mapOrder(order({ createdAt: placed, paidAt: placed }));
    expect(view.createdAt).toBe("01:30:00 2/1/2026");
    expect(view.paidAt).toBe("01:30:00 2/1/2026");
  });

  it("getOrder maps paid_at (empty when never paid online)", () => {
    expect(mapOrder(order()).paidAt).toBe("");
    expect(mapOrder(order({ paidAt: at(1_700_000_000) })).paidAt).not.toBe("");
  });

  it("Order visibility: ViewOrderItem carries the bundle id and discount", () => {
    const view = mapOrder(
      order({
        items: [
          { id: "it1", bundleId: "bundle-1", bundleDiscount: 30000n },
          { id: "it2" },
        ],
      }),
    );
    expect(view.items).toMatchObject([
      { id: "it1", bundleId: "bundle-1", bundleDiscount: 30000 },
      { id: "it2", bundleId: "", bundleDiscount: 0 },
    ]);
  });

  it("Checkout coherence: ViewOrder carries checkout id and platform voucher fields", () => {
    expect(
      mapOrder(
        order({
          checkoutId: "co1",
          platformVoucherCode: "SAVE10",
          platformDiscountAmount: 7000n,
        }),
      ),
    ).toMatchObject({
      checkoutId: "co1",
      platformVoucherCode: "SAVE10",
      platformDiscountAmount: 7000,
    });
  });
});

describe("return view", () => {
  const ret = (status: ReturnStatus, canEscalate: boolean) =>
    mapReturn(
      new OrderReturn({
        id: "r2",
        orderId: "o1",
        reason: "lỗi",
        refundAmount: 1000n,
        status,
        canEscalate,
      }),
    );

  it("Button is shown on an escalable return: canEscalate maps true", () => {
    expect(ret(ReturnStatus.REJECTED, true).canEscalate).toBe(true);
  });

  it("Button is hidden when the return cannot be escalated: canEscalate maps false", () => {
    expect(ret(ReturnStatus.PENDING, false).canEscalate).toBe(false);
  });

  it("names every return status", () => {
    expect(
      [
        ReturnStatus.PENDING,
        ReturnStatus.APPROVED,
        ReturnStatus.REJECTED,
        ReturnStatus.REFUND_DECIDED,
        ReturnStatus.CLOSED,
        ReturnStatus.UNSPECIFIED,
      ].map((s) => getReturnStatusText(s)),
    ).toEqual([
      "Chờ duyệt",
      "Đã duyệt",
      "Đã từ chối",
      "Đã chấp nhận hoàn tiền",
      "Đã đóng",
      "Không xác định",
    ]);
  });

  it("maps the kind of a return, and an unset one to goods", () => {
    expect(
      mapReturn(new OrderReturn({ kind: ReturnKind.REFUND_ONLY })).kind,
    ).toBe(ReturnKind.REFUND_ONLY);
    expect(mapReturn(new OrderReturn()).kind).toBe(ReturnKind.GOODS);
  });
});
