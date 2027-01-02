import { proto3 } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { revalidatePath } from "next/cache";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { reorder } from "@/lib/gateway/cart";
import { cancelOrder, confirmReceipt, createOrder } from "@/lib/gateway/orders";
import { startPayment } from "@/lib/gateway/payment";
import { CancelReason } from "@fe-platform/contract/platform/order/v1/order_pb";
import { PaymentMethod } from "@fe-platform/contract/platform/payment/v1/payment_pb";

import {
  cancelOrderAction,
  checkoutAction,
  confirmReceiptAction,
  reorderAction,
} from "./actions";
import {
  ADDRESS_CHANGED_MESSAGE,
  ADDRESS_NOT_FOUND_MESSAGE,
  PRICE_CHANGED_MESSAGE,
  UNAVAILABLE_RETRY_MESSAGE,
} from "./domain/shippingCopy";

vi.mock("next/cache", () => ({ revalidatePath: vi.fn() }));
vi.mock("@/lib/gateway/cart", () => ({ reorder: vi.fn() }));
vi.mock("@/lib/gateway/orders", () => ({
  createOrder: vi.fn(),
  cancelOrder: vi.fn(),
  confirmReceipt: vi.fn(),
}));
vi.mock("@/lib/gateway/payment", () => ({ startPayment: vi.fn() }));

beforeEach(() => vi.clearAllMocks());

const GENERIC = "Có lỗi xảy ra. Vui lòng tải lại trang và thử lại.";

const ErrorInfo = proto3.makeMessageType("google.rpc.ErrorInfo", [
  { no: 1, name: "reason", kind: "scalar", T: 9 },
  { no: 2, name: "domain", kind: "scalar", T: 9 },
]);

const refusal = (reason: string, code: Code, domain = "order") =>
  new ConnectError("reworded server text", code, undefined, [
    new ErrorInfo({ reason, domain }),
  ]);

const ADDRESS = {
  recipientName: "Nguyễn An",
  phone: "0901234567",
  street: "12 Lê Lợi",
  province: 48,
  wardCode: "20242",
};

describe("checkoutAction", () => {
  it("Checkout coherence: placing an online order goes to the first pay page - online checkout returns the first pay page without creating a payment", async () => {
    vi.mocked(createOrder).mockResolvedValue([
      { id: "o1" },
      { id: "o2" },
    ] as never);
    const res = await checkoutAction({
      addressId: "addr1",
      itemIds: ["it1"],
      paymentMethod: PaymentMethod.MOCK_MOMO,
    });
    expect(startPayment).toHaveBeenCalledTimes(0);
    expect(res).toEqual({
      ok: true,
      data: { orderIds: ["o1", "o2"], nextUrl: "/checkout/pay/o1" },
    });
  });

  it("Checkout coherence: placing an online order goes to the first pay page - COD returns no pay page and no payment is created", async () => {
    vi.mocked(createOrder).mockResolvedValue([{ id: "o1" }] as never);
    const res = await checkoutAction({
      addressId: "addr1",
      itemIds: ["it1"],
      paymentMethod: PaymentMethod.COD,
    });
    expect(startPayment).not.toHaveBeenCalled();
    expect(res).toEqual({
      ok: true,
      data: { orderIds: ["o1"], nextUrl: undefined },
    });
  });

  it("a placed order does not revalidate the checkout page it is leaving", async () => {
    vi.mocked(createOrder).mockResolvedValue([{ id: "o1" }] as never);
    vi.mocked(revalidatePath).mockClear();
    const res = await checkoutAction({
      addressId: "addr1",
      itemIds: ["it1"],
      paymentMethod: PaymentMethod.COD,
    });
    expect(res.ok).toBe(true);
    expect(revalidatePath).not.toHaveBeenCalled();
  });

  it("leads a free checkout to its orders and a mixed one to the payment", async () => {
    const free = (id: string) => ({
      id,
      paymentMethod: PaymentMethod.NOT_NEEDED,
    });
    const money = { id: "o2", paymentMethod: PaymentMethod.MOCK_MOMO };
    const cash = { id: "o3", paymentMethod: PaymentMethod.COD };
    const next = async (
      orders: unknown[],
      method = PaymentMethod.MOCK_MOMO,
    ) => {
      vi.mocked(createOrder).mockResolvedValue(orders as never);
      const res = await checkoutAction({ paymentMethod: method });
      return res.ok ? res.data?.nextUrl : res;
    };
    expect(await next([free("o1"), money])).toBe("/checkout/pay/o2");
    expect(await next([free("o1")])).toBe("/account/orders/o1?success=1");
    expect(await next([free("o1")], PaymentMethod.COD)).toBe(
      "/account/orders/o1?success=1",
    );
    expect(await next([free("o1"), free("o2")])).toBeUndefined();
    expect(await next([free("o1"), cash], PaymentMethod.COD)).toBeUndefined();
  });

  it("sends the xu and the total that the buyer saw", async () => {
    vi.mocked(createOrder).mockResolvedValue([{ id: "o1" }] as never);
    await checkoutAction({ xuAmount: 35200, expectedTotal: 0 });
    expect(vi.mocked(createOrder).mock.calls[0]?.[4]).toMatchObject({
      xuAmount: 35200,
      expectedTotal: 0,
    });
  });

  it("Checkout coherence: placing an online order goes to the first pay page - an online order never starts a payment even when it would fail", async () => {
    vi.mocked(createOrder).mockResolvedValue([{ id: "o9" }] as never);
    vi.mocked(startPayment).mockRejectedValue(new Error("pay down"));
    const res = await checkoutAction({
      addressId: "addr1",
      paymentMethod: PaymentMethod.MOCK_BANK,
    });
    expect(startPayment).not.toHaveBeenCalled();
    expect(res).toEqual({
      ok: true,
      data: { orderIds: ["o9"], nextUrl: "/checkout/pay/o9" },
    });
  });

  it("Checkout coherence: only valid vouchers are placed - scoped vouchers, items and confirmed address reach createOrder and no legacy voucher is sent", async () => {
    vi.mocked(createOrder).mockResolvedValue([{ id: "o1" }] as never);
    await checkoutAction({
      addressId: "addr1",
      itemIds: ["it1", "it2"],
      paymentMethod: PaymentMethod.COD,
      shopVouchers: [{ sellerId: "s1", code: "SHOPA" }],
      platformVoucherCode: "SAVE10",
      confirmedAddress: ADDRESS,
      idempotencyKey: "key-1",
    });
    expect(createOrder).toHaveBeenCalledTimes(1);
    expect(createOrder).toHaveBeenCalledWith(
      "addr1",
      ["it1", "it2"],
      PaymentMethod.COD,
      "key-1",
      {
        shopVouchers: [{ sellerId: "s1", code: "SHOPA" }],
        platformVoucherCode: "SAVE10",
        confirmedAddress: ADDRESS,
      },
    );
  });

  it("Checkout coherence: only valid vouchers are placed - no vouchers means empty slots", async () => {
    vi.mocked(createOrder).mockResolvedValue([{ id: "o1" }] as never);
    await checkoutAction({
      addressId: "addr1",
      paymentMethod: PaymentMethod.COD,
      idempotencyKey: "key-2",
    });
    const opts = vi.mocked(createOrder).mock.calls[0]?.[4];
    expect(opts?.shopVouchers ?? []).toEqual([]);
    expect(opts?.platformVoucherCode ?? "").toBe("");
    expect(vi.mocked(createOrder).mock.calls[0]?.[3]).toBe("key-2");
  });

  it("maps an aborted checkout to a retryable in-progress message", async () => {
    vi.mocked(createOrder).mockRejectedValue(
      new ConnectError("checkout already in progress", Code.Aborted),
    );
    const res = await checkoutAction({
      addressId: "addr1",
      paymentMethod: PaymentMethod.COD,
    });
    expect(res).toEqual({
      ok: false,
      error: "Đơn hàng đang được xử lý, vui lòng thử lại sau giây lát.",
    });
  });

  it("returns an error shape when order creation fails", async () => {
    vi.mocked(createOrder).mockRejectedValue(new Error("no stock"));
    const res = await checkoutAction({
      addressId: "addr1",
      paymentMethod: PaymentMethod.COD,
    });
    expect(res).toEqual({ ok: false, error: GENERIC });
  });
});

describe("checkoutAction error mapping", () => {
  const input = {
    addressId: "addr1",
    paymentMethod: PaymentMethod.COD,
    confirmedAddress: ADDRESS,
    idempotencyKey: "k",
  };

  it("Checkout coherence: an edited address is refused and refreshed - maps address changed", async () => {
    vi.mocked(createOrder).mockRejectedValue(
      refusal("ADDRESS_CHANGED", Code.FailedPrecondition),
    );
    const res = await checkoutAction(input);
    expect(ADDRESS_CHANGED_MESSAGE).toEqual(expect.any(String));
    expect(ADDRESS_CHANGED_MESSAGE.length).toBeGreaterThan(0);
    expect(res).toEqual({
      ok: false,
      error: ADDRESS_CHANGED_MESSAGE,
      addressChanged: true,
    });
    expect(revalidatePath).toHaveBeenCalledWith("/checkout");
    expect(startPayment).not.toHaveBeenCalled();
  });

  it("Checkout coherence: a missing address is explained - maps address not found and leaves other preconditions generic", async () => {
    vi.mocked(createOrder).mockRejectedValue(
      refusal("ADDRESS_NOT_FOUND", Code.FailedPrecondition),
    );
    const res = await checkoutAction({ ...input, addressId: "" });
    expect(ADDRESS_NOT_FOUND_MESSAGE.length).toBeGreaterThan(0);
    expect(res).toEqual({
      ok: false,
      error: ADDRESS_NOT_FOUND_MESSAGE,
      addressNotFound: true,
    });
    expect(res).not.toHaveProperty("addressChanged");
    expect(res).not.toHaveProperty("priceChanged");

    const other = new ConnectError(
      "insufficient wallet balance",
      Code.FailedPrecondition,
    );
    vi.mocked(createOrder).mockRejectedValue(other);
    const generic = await checkoutAction(input);
    expect(generic).toEqual({ ok: false, error: GENERIC });
    expect(generic).not.toHaveProperty("addressNotFound");
    expect(generic).not.toHaveProperty("addressChanged");
  });

  it("Checkout coherence: a missing address is explained - address changed and not found are distinct messages", () => {
    expect(ADDRESS_CHANGED_MESSAGE).not.toBe(ADDRESS_NOT_FOUND_MESSAGE);
  });

  it("Checkout coherence: an identity outage asks the buyer to retry - maps unavailable to a retry message", async () => {
    vi.mocked(createOrder).mockRejectedValue(
      new ConnectError("identity down", Code.Unavailable),
    );
    const res = await checkoutAction(input);
    expect(UNAVAILABLE_RETRY_MESSAGE.length).toBeGreaterThan(0);
    expect(res).toEqual({ ok: false, error: UNAVAILABLE_RETRY_MESSAGE });
    expect(res).not.toHaveProperty("priceChanged");
    expect(res).not.toHaveProperty("addressChanged");
    expect(revalidatePath).not.toHaveBeenCalledWith("/cart");
  });
});

describe("order refusals by reason", () => {
  const input = { addressId: "addr1", paymentMethod: PaymentMethod.COD };

  it.each([
    [
      "OUT_OF_STOCK",
      Code.ResourceExhausted,
      "Có sản phẩm không còn đủ hàng. Vui lòng kiểm tra lại giỏ hàng.",
    ],
    [
      "OWN_LISTING",
      Code.FailedPrecondition,
      "Bạn không thể mua sản phẩm của chính mình.",
    ],
    [
      "VOUCHER_REJECTED",
      Code.FailedPrecondition,
      "Mã giảm giá không còn áp dụng được. Vui lòng bỏ mã hoặc chọn mã khác.",
    ],
    [
      "RESERVATION_LOST",
      Code.FailedPrecondition,
      "Sản phẩm không còn được giữ cho bạn. Vui lòng đặt hàng lại.",
    ],
    [
      "CHECKOUT_DISABLED",
      Code.FailedPrecondition,
      "Chức năng đặt hàng đang tạm ngưng. Vui lòng thử lại sau.",
    ],
    ["SOMETHING_NEW", Code.FailedPrecondition, GENERIC],
  ])(
    "a checkout refused with %s shows its own text",
    async (reason, code, error) => {
      vi.mocked(createOrder).mockRejectedValue(refusal(reason, code));
      expect(await checkoutAction(input)).toEqual({ ok: false, error });
    },
  );

  it.each([
    [
      "XU_SHORT",
      "Số xu của bạn hoặc giá đơn vừa thay đổi. Hãy kiểm tra lại đơn hàng.",
    ],
    [
      "XU_AMOUNT_CHANGED",
      "Số xu của bạn hoặc giá đơn vừa thay đổi. Hãy kiểm tra lại đơn hàng.",
    ],
    [
      "XU_FIRST_PURCHASE_NEEDED",
      "Bạn dùng được xu sau khi hoàn thành một đơn hàng có trả bằng tiền.",
    ],
  ])(
    "asks for a new preview when the xu or the total changed: %s",
    async (reason, error) => {
      vi.mocked(createOrder).mockRejectedValue(
        refusal(reason, Code.FailedPrecondition),
      );
      expect(await checkoutAction(input)).toEqual({
        ok: false,
        error,
        quoteChanged: true,
      });
      expect(revalidatePath).toHaveBeenCalledWith("/checkout");
    },
  );

  it("a refusal of the flash sale limit asks for a lower quantity", async () => {
    vi.mocked(createOrder).mockRejectedValue(
      refusal("FLASH_BUYER_LIMIT", Code.FailedPrecondition),
    );
    expect(await checkoutAction(input)).toEqual({
      ok: false,
      error:
        "Số lượng vượt quá giới hạn flash sale cho mỗi người. Vui lòng giảm số lượng trong giỏ hàng.",
    });
  });

  it("a reason of another service is not read as an order reason", async () => {
    vi.mocked(createOrder).mockRejectedValue(
      refusal("PRICE_CHANGED", Code.FailedPrecondition, "payment"),
    );
    expect(await checkoutAction(input)).toEqual({ ok: false, error: GENERIC });
  });

  it.each(["price changed", "address changed", "address not found"])(
    "an old order service that sends only the text %s gets the generic message",
    async (text) => {
      vi.mocked(createOrder).mockRejectedValue(
        new ConnectError(text, Code.FailedPrecondition),
      );
      expect(await checkoutAction(input)).toEqual({
        ok: false,
        error: GENERIC,
      });
    },
  );

  it("a cancel refused for the order status is explained", async () => {
    vi.mocked(cancelOrder).mockRejectedValue(
      refusal("ORDER_STATUS_NOT_ALLOWED", Code.FailedPrecondition),
    );
    expect(await cancelOrderAction("o1", "changed_mind")).toEqual({
      ok: false,
      error:
        "Trạng thái hiện tại của đơn hàng không cho phép thao tác này. Hãy tải lại trang.",
    });
  });

  it("a reorder of a listing that is gone is explained", async () => {
    vi.mocked(reorder).mockRejectedValue(
      refusal("LISTING_NOT_FOUND", Code.NotFound),
    );
    expect(await reorderAction("o1")).toEqual({
      ok: false,
      error: "Sản phẩm không còn được bán.",
    });
  });
});

describe("checkoutAction price change", () => {
  it("maps price changed to a refresh-worthy failure", async () => {
    vi.mocked(createOrder).mockRejectedValue(
      refusal("PRICE_CHANGED", Code.FailedPrecondition),
    );
    const res = await checkoutAction({
      addressId: "addr1",
      paymentMethod: PaymentMethod.COD,
    });
    expect(res).toEqual({
      ok: false,
      error: PRICE_CHANGED_MESSAGE,
      priceChanged: true,
    });
    expect(revalidatePath).toHaveBeenCalledWith("/cart");
    expect(revalidatePath).toHaveBeenCalledWith("/checkout");
    expect(startPayment).not.toHaveBeenCalled();
  });
});

describe("cancelOrderAction", () => {
  it("cancel sends the reason code (Order lifecycle: cancel sends the reason code with the label)", async () => {
    vi.mocked(cancelOrder).mockResolvedValue({} as never);
    const res = await cancelOrderAction("o1", "wrong_item");
    expect(cancelOrder).toHaveBeenCalledTimes(1);
    expect(cancelOrder).toHaveBeenCalledWith(
      "o1",
      "Shop tư vấn hoặc giao sai phân loại",
      CancelReason.WRONG_ITEM,
    );
    expect(res).toEqual({ ok: true });
    expect(revalidatePath).toHaveBeenCalledWith("/account/orders");
    expect(revalidatePath).toHaveBeenCalledWith("/account/orders/o1");
  });

  it.each([
    [
      "changed_mind",
      "Tôi đổi ý, không muốn mua nữa",
      CancelReason.CHANGED_MIND,
    ],
    [
      "wrong_address",
      "Tôi nhập sai địa chỉ nhận hàng",
      CancelReason.WRONG_ADDRESS,
    ],
    ["damaged", "Sản phẩm bị lỗi / hư hỏng", CancelReason.DAMAGED],
    [
      "delivery_delay",
      "Thời gian giao hàng quá lâu",
      CancelReason.DELIVERY_DELAY,
    ],
  ])(
    "cancel sends the reason code for %s (Order lifecycle: cancel sends the reason code with the label)",
    async (value, label, code) => {
      vi.mocked(cancelOrder).mockResolvedValue({} as never);
      await cancelOrderAction("o1", value);
      expect(cancelOrder).toHaveBeenCalledWith("o1", label, code);
    },
  );

  it.each([
    "payment_expired",
    "admin_force_fail",
    "",
    "CHANGED_MIND",
    "Tôi muốn thay đổi địa chỉ hoặc đổi ý",
    "toString",
    "__proto__",
  ])(
    "unknown cancel reason %j is refused before any call (Order lifecycle: an unknown cancel reason is refused before any call)",
    async (value) => {
      const res = await cancelOrderAction("o1", value);
      expect(res).toEqual({ ok: false, error: "Lý do hủy không hợp lệ." });
      expect(cancelOrder).not.toHaveBeenCalled();
      expect(revalidatePath).not.toHaveBeenCalled();
    },
  );

  it("a missing reason is refused before any call (Order lifecycle: an unknown cancel reason is refused before any call)", async () => {
    const res = await cancelOrderAction("o1");
    expect(res).toEqual({ ok: false, error: "Lý do hủy không hợp lệ." });
    expect(cancelOrder).not.toHaveBeenCalled();
  });

  it("cancel of a foreign order is refused (Order lifecycle: cancelling an order that is not the buyer's is refused)", async () => {
    vi.mocked(cancelOrder).mockRejectedValue(
      new ConnectError("order not found", Code.PermissionDenied),
    );
    const res = await cancelOrderAction("o2", "changed_mind");
    expect(res.ok).toBe(false);
    if (!res.ok) expect(res.error).toBe(GENERIC);
    expect(revalidatePath).toHaveBeenCalledWith("/account/orders/o2");
  });

  it("returns the error shape without throwing and reads the order again (Order lifecycle: cancelling an order that is not the buyer's is refused)", async () => {
    vi.mocked(cancelOrder).mockRejectedValue(new Error("invalid status"));
    const res = await cancelOrderAction("o1", "changed_mind");
    expect(res).toEqual({ ok: false, error: GENERIC });
    expect(revalidatePath).toHaveBeenCalledWith("/account/orders/o1");
  });
});

describe("reorderAction", () => {
  it("returns the item count as data and revalidates", async () => {
    vi.mocked(reorder).mockResolvedValue({ totalItems: 3 } as never);
    const res = await reorderAction("o1");
    expect(reorder).toHaveBeenCalledWith("o1");
    expect(res).toEqual({ ok: true, data: { totalItems: 3 } });
    expect(revalidatePath).toHaveBeenCalledWith("/cart");
    expect(revalidatePath).toHaveBeenCalledWith("/account/orders");
    expect(revalidatePath).toHaveBeenCalledWith("/account/orders/o1");
  });

  it("returns the error shape when the gateway throws", async () => {
    vi.mocked(reorder).mockRejectedValue(new Error("empty"));
    await expect(reorderAction("o1")).resolves.toEqual({
      ok: false,
      error: GENERIC,
    });
  });
});

describe("confirmReceiptAction", () => {
  it("Order lifecycle: confirming receipt calls the server and completes the order - action calls confirmReceipt and revalidates list and detail", async () => {
    vi.mocked(confirmReceipt).mockResolvedValue({ id: "o1" } as never);
    const res = await confirmReceiptAction("o1");
    expect(res.ok).toBe(true);
    expect(confirmReceipt).toHaveBeenCalledTimes(1);
    expect(confirmReceipt).toHaveBeenCalledWith("o1");
    expect(revalidatePath).toHaveBeenCalledWith("/account/orders");
    expect(revalidatePath).toHaveBeenCalledWith("/account/orders/o1");
  });

  it("Order lifecycle: a confirm that lost to auto-complete is explained - confirm after auto-complete is explained", async () => {
    vi.mocked(confirmReceipt).mockRejectedValue(
      new ConnectError("order is not shipped", Code.FailedPrecondition),
    );
    const res = await confirmReceiptAction("o1");
    expect(res).toEqual({ ok: false, error: "Đơn hàng đã được hoàn thành." });
    expect(revalidatePath).toHaveBeenCalledWith("/account/orders");
    expect(revalidatePath).toHaveBeenCalledWith("/account/orders/o1");
  });

  it("Order lifecycle: a refused confirm shows the server error - refused confirm returns the server error", async () => {
    vi.mocked(confirmReceipt).mockRejectedValue(new Error("forbidden"));
    const res = await confirmReceiptAction("o1");
    expect(res).toEqual({ ok: false, error: GENERIC });
    expect(revalidatePath).not.toHaveBeenCalled();
  });

  it("Order lifecycle: a refused confirm shows the server error - permission denied is not mapped to completed", async () => {
    vi.mocked(confirmReceipt).mockRejectedValue(
      new ConnectError("not your order", Code.PermissionDenied),
    );
    const res = await confirmReceiptAction("o1");
    expect(res.ok).toBe(false);
    expect(res.ok === false && res.error).not.toBe(
      "Đơn hàng đã được hoàn thành.",
    );
    expect(revalidatePath).not.toHaveBeenCalled();
  });
});

describe("confirm before delivery", () => {
  it("a confirm before delivery is not read as completed", async () => {
    vi.mocked(confirmReceipt).mockRejectedValue(
      refusal("ORDER_NOT_DELIVERED", Code.FailedPrecondition),
    );
    await expect(confirmReceiptAction("o1")).resolves.toEqual({
      ok: false,
      error:
        "Đơn hàng chưa được giao đến bạn. Hãy thử lại sau khi nhận được hàng.",
    });
    expect(revalidatePath).toHaveBeenCalledWith("/account/orders/o1");
  });
});
