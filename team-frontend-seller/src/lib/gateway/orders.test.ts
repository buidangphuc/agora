import { Code, ConnectError } from "@connectrpc/connect";
import { beforeEach, describe, expect, it, vi } from "vitest";

import {
  CancelReason,
  OrderStatus,
  ReturnStatus,
} from "@/generated/platform/order/v1/order_pb.js";
import { PaymentMethod } from "@/generated/platform/payment/v1/payment_pb.js";

import { makeClients } from "./client.js";
import {
  getOrder,
  listOrderReturns,
  listSellerOrders,
  listSellerOrdersPage,
  updateOrderStatus,
} from "./orders.js";

vi.mock("./client.js", () => ({ makeClients: vi.fn() }));
vi.mock("./session.js", () => ({
  getToken: vi.fn(() => "test-token"),
  SESSION_COOKIE: "session",
}));

function stubOrder(rpcs: Record<string, ReturnType<typeof vi.fn>>) {
  const order = {
    getOrder: vi.fn(),
    listSellerOrders: vi.fn(),
    updateOrderStatus: vi.fn(),
    ...rpcs,
  };
  vi.mocked(makeClients).mockReturnValue({ order } as never);
  return order;
}

const protoOrder = {
  id: "o1",
  buyerId: "b1",
  sellerId: "s1",
  status: OrderStatus.PENDING,
  totalAmount: 120000n,
  itemsSubtotal: 100000n,
  shippingFee: 20000n,
  paymentMethod: PaymentMethod.COD,
  currency: "VND",
  trackingNumber: "TRK1",
  shippingAddress: {
    recipientName: "A",
    phone: "090",
    street: "1 Main",
    ward: "W",
    district: "D",
    city: "HCM",
  },
  items: [
    {
      id: "it1",
      listingId: "l1",
      variantId: "v1",
      title: "Item",
      variantName: "Red",
      quantity: 2,
      unitPrice: 50000n,
      imageUrl: "img.png",
    },
  ],
  createdAt: { seconds: 1_700_000_000 },
};

beforeEach(() => vi.clearAllMocks());

describe("orders gateway wrapper", () => {
  it("getOrder returns null when the RPC fails", async () => {
    stubOrder({ getOrder: vi.fn().mockRejectedValue(new Error("nope")) });
    await expect(getOrder("o1")).resolves.toBeNull();
  });

  it("getOrder returns null when the order is absent", async () => {
    stubOrder({ getOrder: vi.fn().mockResolvedValue({ order: undefined }) });
    await expect(getOrder("o1")).resolves.toBeNull();
  });

  it("getOrder view-maps the order", async () => {
    stubOrder({ getOrder: vi.fn().mockResolvedValue({ order: protoOrder }) });
    const res = await getOrder("o1");
    expect(res).toMatchObject({
      id: "o1",
      status: OrderStatus.PENDING,
      statusText: "Chờ xử lý",
      totalAmount: 120000,
      itemsSubtotal: 100000,
      shippingFee: 20000,
      addressFull: "1 Main, W, D, HCM",
      recipientName: "A",
    });
    expect(res?.items[0]).toMatchObject({ id: "it1", unitPrice: 50000 });
  });

  it("updateOrderStatus throws when the gateway returns no order", async () => {
    stubOrder({ updateOrderStatus: vi.fn().mockResolvedValue({}) });
    await expect(
      updateOrderStatus("o1", OrderStatus.SHIPPED, "TRK9"),
    ).rejects.toThrow("update order status failed");
  });

  it("Order lifecycle: ViewOrder deadlines are ISO strings, empty when unset", async () => {
    const ts = (sec: number) => ({ seconds: BigInt(sec), nanos: 0 });
    stubOrder({
      getOrder: vi
        .fn()
        .mockResolvedValueOnce({ order: protoOrder })
        .mockResolvedValueOnce({
          order: {
            ...protoOrder,
            paymentDueAt: ts(1_700_000_000),
            shipBy: ts(1_700_000_100),
            shippedAt: ts(1_700_000_200),
            completedAt: ts(1_700_000_300),
            returnWindowEndsAt: ts(1_700_000_400),
            autoCompleteAt: ts(1_700_000_500),
            cancelReason: CancelReason.PAYMENT_EXPIRED,
          },
        }),
    });
    const bare = await getOrder("o1");
    for (const k of [
      "paymentDueAt",
      "shipBy",
      "shippedAt",
      "completedAt",
      "returnWindowEndsAt",
      "autoCompleteAt",
    ] as const) {
      expect(bare?.[k]).toBe("");
    }
    expect(bare?.cancelReason).toBe(CancelReason.UNSPECIFIED);

    const full = await getOrder("o1");
    expect(full?.paymentDueAt).toBe(new Date(1_700_000_000_000).toISOString());
    expect(full?.shipBy).toBe(new Date(1_700_000_100_000).toISOString());
    expect(full?.shippedAt).toBe(new Date(1_700_000_200_000).toISOString());
    expect(full?.completedAt).toBe(new Date(1_700_000_300_000).toISOString());
    expect(full?.returnWindowEndsAt).toBe(
      new Date(1_700_000_400_000).toISOString(),
    );
    expect(full?.autoCompleteAt).toBe(
      new Date(1_700_000_500_000).toISOString(),
    );
    expect(full?.cancelReason).toBe(CancelReason.PAYMENT_EXPIRED);
  });

  it("getOrder shows placement and payment times in Vietnam time on a UTC host", async () => {
    vi.stubEnv("TZ", "UTC");
    const at = { seconds: BigInt(Date.UTC(2026, 0, 1, 18, 30) / 1000) };
    stubOrder({
      getOrder: vi.fn().mockResolvedValue({
        order: { ...protoOrder, createdAt: at, paidAt: at },
      }),
    });
    const order = await getOrder("o1");
    expect(order?.createdAt).toBe("01:30:00 2/1/2026");
    expect(order?.paidAt).toBe("01:30:00 2/1/2026");
    vi.unstubAllEnvs();
  });

  it("getOrder maps paid_at (empty when never paid online)", async () => {
    stubOrder({
      getOrder: vi
        .fn()
        .mockResolvedValueOnce({ order: protoOrder })
        .mockResolvedValueOnce({
          order: { ...protoOrder, paidAt: { seconds: 1_700_000_000 } },
        }),
    });
    expect((await getOrder("o1"))?.paidAt).toBe("");
    expect((await getOrder("o1"))?.paidAt).not.toBe("");
  });

  it("listOrderReturns maps the returns through the gateway", async () => {
    const listOrderReturnsRpc = vi.fn().mockResolvedValue({
      returns: [
        {
          id: "r1",
          orderId: "o1",
          reason: "hỏng",
          refundAmount: 200000n,
          status: ReturnStatus.REFUNDED,
          canEscalate: false,
        },
      ],
    });
    stubOrder({ listOrderReturns: listOrderReturnsRpc });
    const res = await listOrderReturns("o1");
    expect(listOrderReturnsRpc).toHaveBeenCalledWith({ orderId: "o1" });
    expect(res).toEqual([
      {
        id: "r1",
        orderId: "o1",
        reason: "hỏng",
        refundAmount: 200000,
        status: ReturnStatus.REFUNDED,
        statusText: "Đã hoàn tiền",
        canEscalate: false,
      },
    ]);
  });

  it("Checkout coherence: ViewOrder carries checkout id and platform voucher fields", async () => {
    stubOrder({
      getOrder: vi.fn().mockResolvedValue({
        order: {
          ...protoOrder,
          checkoutId: "co1",
          platformVoucherCode: "SAVE10",
          platformDiscountAmount: 7000n,
        },
      }),
    });
    await expect(getOrder("o1")).resolves.toMatchObject({
      checkoutId: "co1",
      platformVoucherCode: "SAVE10",
      platformDiscountAmount: 7000,
    });
  });

  it("Button is shown on an escalable return: canEscalate maps true", async () => {
    stubOrder({
      listOrderReturns: vi.fn().mockResolvedValue({
        returns: [
          {
            id: "r2",
            orderId: "o1",
            reason: "lỗi",
            refundAmount: 1000n,
            status: ReturnStatus.REJECTED,
            canEscalate: true,
          },
        ],
      }),
    });
    const res = await listOrderReturns("o1");
    expect(res[0]?.canEscalate).toBe(true);
  });

  it("Button is hidden when the return cannot be escalated: canEscalate maps false", async () => {
    stubOrder({
      listOrderReturns: vi.fn().mockResolvedValue({
        returns: [
          {
            id: "r3",
            orderId: "o1",
            reason: "lỗi",
            refundAmount: 1000n,
            status: ReturnStatus.PENDING,
            canEscalate: false,
          },
        ],
      }),
    });
    const res = await listOrderReturns("o1");
    expect(res[0]?.canEscalate).toBe(false);
  });
});

describe("listSellerOrdersPage", () => {
  const pageRes = {
    orders: [protoOrder],
    page: { nextCursor: "c20", total: 45n },
    statusCounts: [
      { status: OrderStatus.PENDING, count: 10n },
      { status: OrderStatus.PAID, count: 5n },
      { status: OrderStatus.SHIPPED, count: 20n },
      { status: OrderStatus.COMPLETED, count: 9n },
      { status: OrderStatus.CANCELLED, count: 1n },
    ],
  };

  it("First page of a large shop: sends page_size 20 with an empty cursor in one call", async () => {
    const order = stubOrder({
      listSellerOrders: vi.fn().mockResolvedValue(pageRes),
    });
    await listSellerOrdersPage({});
    expect(order.listSellerOrders).toHaveBeenCalledTimes(1);
    const req = order.listSellerOrders.mock.calls[0][0];
    expect(req.page).toEqual({ cursor: "", pageSize: 20 });
    expect(req.query ?? "").toBe("");
    expect(req.statuses ?? []).toEqual([]);
  });

  it("Status tab filters on the server: statuses and query are sent as given", async () => {
    const order = stubOrder({
      listSellerOrders: vi.fn().mockResolvedValue(pageRes),
    });
    await listSellerOrdersPage({
      statuses: [OrderStatus.PENDING, OrderStatus.PAID],
      query: "ab12cd34",
      cursor: "c9",
    });
    const req = order.listSellerOrders.mock.calls[0][0];
    expect(req.statuses).toEqual([OrderStatus.PENDING, OrderStatus.PAID]);
    expect(req.query).toBe("ab12cd34");
    expect(req.page).toEqual({ cursor: "c9", pageSize: 20 });
  });

  it("Badges stay stable while searching: view model carries statusCounts, nextCursor and total as numbers", async () => {
    stubOrder({ listSellerOrders: vi.fn().mockResolvedValue(pageRes) });
    const res = await listSellerOrdersPage({});
    expect(res.orders).toHaveLength(1);
    expect(res.orders[0].id).toBe("o1");
    expect(res.nextCursor).toBe("c20");
    expect(res.total).toBe(45);
    expect(res.statusCounts[OrderStatus.PENDING]).toBe(10);
    expect(res.statusCounts[OrderStatus.PAID]).toBe(5);
    expect(res.statusCounts[OrderStatus.SHIPPED]).toBe(20);
    expect(res.statusCounts[OrderStatus.COMPLETED]).toBe(9);
    expect(res.statusCounts[OrderStatus.CANCELLED]).toBe(1);
  });

  it("Last page has no next link: a response without page gives an empty nextCursor", async () => {
    stubOrder({
      listSellerOrders: vi.fn().mockResolvedValue({ orders: [protoOrder] }),
    });
    const res = await listSellerOrdersPage({});
    expect(res.nextCursor).toBe("");
  });

  it("Orders page unknown cursor shows the retry state: a server error is thrown, not swallowed", async () => {
    stubOrder({
      listSellerOrders: vi
        .fn()
        .mockRejectedValue(
          new ConnectError("bad cursor", Code.InvalidArgument),
        ),
    });
    await expect(
      listSellerOrdersPage({ cursor: "not-a-cursor" }),
    ).rejects.toBeInstanceOf(ConnectError);
  });

  it("Search text stays out of the server logs: a failing search logs nothing with the query", async () => {
    const spies = (["log", "info", "warn", "error", "debug"] as const).map(
      (m) => vi.spyOn(console, m).mockImplementation(() => {}),
    );
    stubOrder({
      listSellerOrders: vi.fn().mockRejectedValue(new Error("down")),
    });
    await expect(
      listSellerOrdersPage({ query: "SECRET-needle-42" }),
    ).rejects.toThrow();
    const out = spies
      .flatMap((s) => s.mock.calls)
      .flat()
      .map(String)
      .join(" ");
    for (const s of spies) s.mockRestore();
    expect(out).not.toContain("SECRET-needle-42");
  });

  it("First page of a large shop: listSellerOrders keeps its signature and sends no page", async () => {
    const order = stubOrder({
      listSellerOrders: vi.fn().mockResolvedValue({ orders: [protoOrder] }),
    });
    await listSellerOrders(OrderStatus.SHIPPED);
    expect(order.listSellerOrders).toHaveBeenCalledWith({
      statusFilter: OrderStatus.SHIPPED,
    });
  });
});
