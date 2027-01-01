import { Timestamp } from "@bufbuild/protobuf";
import { afterEach, describe, expect, it, vi } from "vitest";

import {
  CancelReason,
  Order,
  OrderReturn,
  OrderStatus,
  ReturnKind,
  ReturnStatus,
  UndoMoneyState,
} from "../generated/platform/order/v1/order_pb";
import { PaymentMethod } from "../generated/platform/payment/v1/payment_pb";
import {
  BUYER_CASH_TEXT,
  RETURN_KIND_TEXT,
  SELLER_CASH_TEXT,
  STAFF_CASH_TEXT,
  getCashText,
  getReturnKindText,
  getReturnStatusText,
  isCashState,
  mapOrder,
  mapReturn,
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
      statusText: "Chờ xử lý",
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
      expect(mapOrder(order({ status })).statusText).toBe("Không xác định");
    }
  });

  it("a delivered order reads Đã giao", () => {
    const shipped = order({ status: OrderStatus.SHIPPED });
    expect(mapOrder(shipped).statusText).toBe("Đang giao hàng");
    const delivered = order({
      status: OrderStatus.SHIPPED,
      deliveredAt: at(1_700_000_000),
    });
    expect(mapOrder(delivered).statusText).toBe("Đã giao");
    const completed = order({
      status: OrderStatus.COMPLETED,
      deliveredAt: at(1_700_000_000),
    });
    expect(mapOrder(completed).statusText).toBe("Đã hoàn thành");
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
      paymentMethodText: "Không cần thanh toán",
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
      ].map(getReturnStatusText),
    ).toEqual([
      "Chờ duyệt",
      "Đã duyệt",
      "Đã từ chối",
      "Đã chấp nhận hoàn tiền",
      "Đã đóng",
      "Chưa xác định",
    ]);
  });

  it("names every kind of return", () => {
    const kinds = Object.values(ReturnKind).filter(
      (k): k is ReturnKind => typeof k === "number",
    );
    const named = kinds.filter(
      (k): k is Exclude<ReturnKind, ReturnKind.UNSPECIFIED> =>
        k !== ReturnKind.UNSPECIFIED,
    );
    expect(named.map((k) => RETURN_KIND_TEXT[k])).toEqual([
      "Trả hàng",
      "Hoàn tiền thiện chí",
    ]);
    for (const kind of named) {
      expect(mapReturn(new OrderReturn({ kind })).kind).toBe(kind);
    }
    const unset = mapReturn(new OrderReturn()).kind;
    expect(unset).toBe(ReturnKind.GOODS);
    expect(RETURN_KIND_TEXT[unset]).toBe("Trả hàng");
  });

  it("reads a kind that this build does not know as unknown", () => {
    const { kind } = mapReturn(new OrderReturn({ kind: 99 as ReturnKind }));
    expect(getReturnKindText(kind)).toBe("Chưa xác định");
    expect(getReturnKindText(ReturnKind.GOODS)).toBe("Trả hàng");
    expect(getReturnKindText(ReturnKind.REFUND_ONLY)).toBe(
      "Hoàn tiền thiện chí",
    );
  });

  it("maps the refund deadline to ISO-8601, and an unset one to empty", () => {
    const deadline = mapReturn(
      new OrderReturn({
        status: ReturnStatus.APPROVED,
        autoRefundAt: Timestamp.fromDate(new Date("2026-12-26T03:00:00Z")),
      }),
    );
    expect(deadline.autoRefundAt).toBe("2026-12-26T03:00:00.000Z");
    expect(ret(ReturnStatus.APPROVED, false).autoRefundAt).toBe("");
  });

  it("maps the parts of a cash return and when they became final", () => {
    const valued = mapReturn(
      new OrderReturn({
        status: ReturnStatus.APPROVED,
        cashPart: 30000n,
        xuPart: 20000n,
        voucherPart: 5000n,
        valuedAt: Timestamp.fromDate(new Date("2026-12-26T03:00:00Z")),
      }),
    );
    expect(valued).toMatchObject({
      cashPart: 30000,
      xuPart: 20000,
      voucherPart: 5000,
      valuedAt: "2026-12-26T03:00:00.000Z",
    });
    expect(ret(ReturnStatus.APPROVED, false)).toMatchObject({
      xuPart: 0,
      valuedAt: "",
    });
  });
});

describe("cash of a return", () => {
  const texts = (table: Record<number, string>) =>
    Object.fromEntries(
      Object.entries(table).map(([state, text]) => [
        UndoMoneyState[Number(state)],
        text,
      ]),
    );

  it("names every cash state for buyer, seller and staff", () => {
    expect(texts(BUYER_CASH_TEXT)).toEqual({
      SELLER_OWES: "Người bán cần trả bạn {tiền} tiền mặt",
      SELLER_SAYS_PAID: "Người bán báo đã trả {tiền}",
      SELLER_OWES_RULED: "Agora yêu cầu người bán trả bạn {tiền}",
      CASH_DONE: "Đã xong khoản tiền mặt",
      CASH_CLOSED: "Agora đã đóng khoản tiền mặt này",
    });
    expect(texts(SELLER_CASH_TEXT)).toEqual({
      SELLER_OWES: 'Trả {tiền} tiền mặt cho người mua, rồi bấm "Đã trả"',
      SELLER_SAYS_PAID: "Chờ người mua xác nhận",
      SELLER_OWES_RULED: "Agora yêu cầu bạn trả {tiền} cho người mua",
      CASH_DONE: "Đã xong khoản tiền mặt",
      CASH_CLOSED: "Agora đã đóng khoản tiền mặt này",
    });
    expect(texts(STAFF_CASH_TEXT)).toEqual({
      SELLER_OWES: "Người bán chưa trả",
      SELLER_SAYS_PAID: "Người bán báo đã trả",
      SELLER_OWES_RULED: "Phải trả theo phán quyết",
      CASH_DONE: "Đã xong",
      CASH_CLOSED: "Agora đã đóng",
    });
  });

  it("takes no state of a provider refund for cash", () => {
    const cash = Object.values(UndoMoneyState).filter(
      (state): state is UndoMoneyState =>
        typeof state === "number" && isCashState(state),
    );
    expect(cash.map((state) => UndoMoneyState[state]).sort()).toEqual([
      "CASH_CLOSED",
      "CASH_DONE",
      "SELLER_OWES",
      "SELLER_OWES_RULED",
      "SELLER_SAYS_PAID",
    ]);
  });

  it("maps the cash state of a return", () => {
    const owed = mapReturn(
      new OrderReturn({ moneyState: UndoMoneyState.SELLER_OWES }),
    );
    expect(owed.moneyState).toBe(UndoMoneyState.SELLER_OWES);
    expect(mapReturn(new OrderReturn()).moneyState).toBe(
      UndoMoneyState.UNSPECIFIED,
    );
  });

  it("puts the cash into the text of a state, and has none without cash", () => {
    expect(
      getCashText(BUYER_CASH_TEXT, UndoMoneyState.SELLER_OWES, 30000),
    ).toBe("Người bán cần trả bạn 30.000₫ tiền mặt");
    for (const state of [
      UndoMoneyState.UNSPECIFIED,
      UndoMoneyState.NOTHING_TO_SEND,
    ]) {
      expect(getCashText(BUYER_CASH_TEXT, state, 30000)).toBe("");
    }
  });
});
