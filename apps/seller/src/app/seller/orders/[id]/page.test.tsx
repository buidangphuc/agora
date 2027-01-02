import { listOrderDisputes } from "@/lib/gateway/disputes";
import { getTracking } from "@/lib/gateway/orders";
import { getOrderStatement } from "@/lib/gateway/payment";
import { getPrincipal } from "@/lib/gateway/session";
import { listOrderUndos } from "@/lib/gateway/undos";
import {
  CancelReason,
  OrderStatus,
  ReturnKind,
  ReturnReason,
  ReturnRejectReason,
  OrderStatus as Status,
  UndoAction,
  UndoActor,
  UndoBearer,
  UndoChannel,
  UndoKind,
  UndoStage,
  UndoStockState,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import {
  PaymentMethod,
  UndoBookingState,
  UndoRefusal,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { render, screen } from "@testing-library/react";
import { notFound } from "next/navigation";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { loadSellerOrder } from "./data";
import SellerOrderDetailPage from "./page";

vi.mock("next/navigation", () => ({
  useRouter: () => ({ replace: vi.fn(), refresh: vi.fn() }),
  usePathname: () => "/seller/orders/o1",
  redirect: vi.fn(),
  notFound: vi.fn(),
}));
vi.mock("@/lib/gateway/session", () => ({ getPrincipal: vi.fn() }));
vi.mock("@/lib/gateway/orders", () => ({
  getTracking: vi.fn(),
}));
vi.mock("@/lib/gateway/undos", () => ({ listOrderUndos: vi.fn() }));
vi.mock("@/lib/gateway/disputes", () => ({
  listOrderDisputes: vi.fn(async () => ({ status: "ok", disputes: [] })),
}));
vi.mock("@/lib/gateway/payment", () => ({
  getOrderStatement: vi.fn(),
}));
vi.mock("./data", async () => {
  const actual = await vi.importActual<typeof import("./data")>("./data");
  return { ...actual, loadSellerOrder: vi.fn() };
});
vi.mock("@/features/seller/actions", () => ({
  shipOrderAction: vi.fn(),
  approveReturnAction: vi.fn(),
  rejectReturnAction: vi.fn(),
  refundReturnAction: vi.fn(),
}));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => ({ success: vi.fn(), error: vi.fn(), info: vi.fn() }),
}));

function shippedOrder(over: Record<string, unknown> = {}) {
  return {
    id: "o1234567-aaaa",
    buyerId: "buyer-1",
    sellerId: "seller-1",
    status: OrderStatus.SHIPPED,
    totalAmount: 250000,
    xuAmount: 0,
    orderValue: 250000,
    itemsSubtotal: 250000,
    shippingFee: 0,
    paymentMethod: 0,
    currency: "VND",
    discountAmount: 0,
    voucherCode: "",
    recipientName: "An",
    phone: "0900000000",
    addressFull: "1 Lê Lợi",
    trackingNumber: "TRK1",
    items: [],
    createdAt: "01/10/2026",
    paidAt: "",
    paymentDueAt: "",
    shipBy: "",
    shippedAt: "2026-10-02T00:00:00.000Z",
    completedAt: "",
    returnWindowEndsAt: "",
    autoCompleteAt: "2026-10-09T00:00:00.000Z",
    cancelReason: 0,
    ...over,
  };
}

async function renderPage(tab?: string) {
  const ui = await SellerOrderDetailPage({
    params: Promise.resolve({ id: "o1234567-aaaa" }),
    searchParams: Promise.resolve(tab ? { tab } : {}),
  });
  return render(ui);
}

describe("Order lifecycle: only the buyer view offers the receipt button", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(getPrincipal).mockReturnValue({
      id: "seller-1",
      scopes: [],
    } as never);
    vi.mocked(getOrderStatement).mockResolvedValue({ status: "none" });
    vi.mocked(getTracking).mockResolvedValue({ status: "waiting" });
  });

  it("seller view has no receipt button", async () => {
    vi.mocked(loadSellerOrder).mockResolvedValue(shippedOrder() as never);
    await renderPage();
    // The page really rendered the SHIPPED order for its seller...
    expect(screen.getAllByText(/Đơn hàng #o1234567/).length).toBeGreaterThan(0);
    // ...and it never offers the buyer-only receipt action.
    expect(screen.queryByText(/Đã nhận được hàng/)).toBeNull();
    expect(
      screen.queryByRole("button", { name: /Đã nhận được hàng/ }),
    ).toBeNull();
  });

  it("an admin does not find the order of another seller", async () => {
    vi.mocked(getPrincipal).mockReturnValue({
      id: "admin-1",
      scopes: ["order.admin"],
    } as never);
    vi.mocked(loadSellerOrder).mockResolvedValue(shippedOrder() as never);
    await SellerOrderDetailPage({
      params: Promise.resolve({ id: "o1234567-aaaa" }),
    });
    expect(notFound).toHaveBeenCalled();
    expect(getTracking).not.toHaveBeenCalled();
  });
});

const NO_UNDOS = {
  status: "ok" as const,
  undos: [],
  canRequestReturn: false,
  canCancel: false,
};

const claim = {
  key: "r1",
  undoId: "",
  returnId: "r1",
  orderId: "o1234567-aaaa",
  kind: UndoKind.RETURN,
  stage: UndoStage.REFUND_SCHEDULED,
  channel: UndoChannel.SELLER_CASH,
  borneBy: UndoBearer.SELLER,
  actor: UndoActor.UNSPECIFIED,
  openedAt: "",
  stageAt: "",
  deadlineAt: "",
  asked: 200000,
  money: 200000,
  xu: 0,
  estimated: true,
  partsUnknown: false,
  xuReturned: false,
  paidByHand: false,
  cancelReason: CancelReason.UNSPECIFIED,
  returnReason: ReturnReason.DEFECTIVE,
  rejectReason: ReturnRejectReason.UNSPECIFIED,
  returnNote: "",
  staffNote: "",
  platformVoucher: 0,
  sellerNet: 0,
  bookingState: UndoBookingState.UNSPECIFIED,
  refusal: UndoRefusal.UNSPECIFIED,
  cashReported: false,
  awarded: 0,
  disputeId: "",
  disputeOpenedAt: "",
  disputeUnconfirmed: false,
  orderMoneyHeld: false,
  actions: [UndoAction.REFUND_NOW, UndoAction.REJECT],
  returnKind: ReturnKind.GOODS,
  lines: [],
  stockState: UndoStockState.NONE,
  shipping: 0,
};

function printed(): (element: Element) => boolean {
  const css = [...document.querySelectorAll("style")]
    .map((style) => style.textContent)
    .join("");
  const hidden = /@media print \{\s*([^{]+)\{\s*display: none !important/.exec(
    css,
  )?.[1];
  expect(hidden).toBeDefined();
  return (element) => {
    for (let node: Element | null = element; node; node = node.parentElement) {
      if (node.matches(hidden as string)) return false;
    }
    return true;
  };
}

describe("Order page print", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(getPrincipal).mockReturnValue({
      id: "seller-1",
      scopes: [],
    } as never);
    vi.mocked(loadSellerOrder).mockResolvedValue(shippedOrder() as never);
    vi.mocked(getOrderStatement).mockResolvedValue({
      status: "ok",
      statement: {
        entries: [],
        totals: [],
        net: 0,
        commissionRatePercent: 5,
        xuCredited: 0,
        releasedAt: "",
        cash: { received: 250000, givenBack: 0 },
      },
    });
    vi.mocked(listOrderUndos).mockResolvedValue({
      ...NO_UNDOS,
      undos: [claim],
    });
  });

  it("prints the packing slip and nothing outside it", async () => {
    await renderPage();
    const isPrinted = printed();
    const slip = screen.getByTestId("packing-slip");
    expect(isPrinted(slip)).toBe(true);
    expect(isPrinted(screen.getByText("1 Lê Lợi"))).toBe(true);
    expect(isPrinted(screen.getByTestId("order-statement-card"))).toBe(false);
    expect(
      [...document.body.querySelectorAll("*")].filter(
        (node) =>
          !slip.contains(node) && !node.contains(slip) && isPrinted(node),
      ),
    ).toEqual([]);
  });

  it("prints no return with what the wallet paid", async () => {
    await renderPage("returns");
    const isPrinted = printed();
    expect(isPrinted(screen.getByTestId("seller-returns"))).toBe(false);
  });

  it("offers no hand-over for an order that waits for its payment", async () => {
    vi.mocked(loadSellerOrder).mockResolvedValue(
      shippedOrder({
        status: OrderStatus.PENDING,
        paymentMethod: PaymentMethod.MOCK_MOMO,
      }) as never,
    );
    await renderPage();
    expect(
      screen.queryByRole("button", { name: "Giao cho Chuồn Chuồn" }),
    ).toBeNull();
  });

  it("offers the hand-over for a cash order", async () => {
    vi.mocked(loadSellerOrder).mockResolvedValue(
      shippedOrder({
        status: OrderStatus.PENDING,
        paymentMethod: PaymentMethod.COD,
      }) as never,
    );
    await renderPage();
    expect(
      screen.getByRole("button", { name: "Giao cho Chuồn Chuồn" }),
    ).toBeInTheDocument();
  });
});

describe("Order page statement card", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(getPrincipal).mockReturnValue({
      id: "seller-1",
      scopes: [],
    } as never);
    vi.mocked(getTracking).mockResolvedValue({ status: "waiting" });
  });

  it("renders the statement of the order for the owning seller", async () => {
    vi.mocked(loadSellerOrder).mockResolvedValue(shippedOrder() as never);
    vi.mocked(getOrderStatement).mockResolvedValue({
      status: "ok",
      statement: {
        entries: [],
        totals: [],
        net: 0,
        commissionRatePercent: 5,
        xuCredited: 0,
        releasedAt: "",
        cash: { received: 250000, givenBack: 0 },
      },
    });
    await renderPage();
    expect(getOrderStatement).toHaveBeenCalledWith("o1234567-aaaa");
    expect(screen.getByTestId("order-statement-card")).toHaveTextContent(
      "Bạn đã nhận 250.000đ tiền mặt của đơn này.",
    );
  });

  it("a failed statement degrades only the card", async () => {
    vi.mocked(loadSellerOrder).mockResolvedValue(shippedOrder() as never);
    vi.mocked(getOrderStatement).mockResolvedValue({ status: "unavailable" });
    await renderPage();
    expect(
      screen.getByText("Chưa tải được đối soát thanh toán"),
    ).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Thử lại" })).toHaveAttribute(
      "href",
      "/seller/orders/o1234567-aaaa",
    );
    expect(screen.getByText("1 Lê Lợi")).toBeInTheDocument();
  });

  it("not-settled order shows the not-settled state and the rest of the page", async () => {
    vi.mocked(loadSellerOrder).mockResolvedValue(shippedOrder() as never);
    vi.mocked(getOrderStatement).mockResolvedValue({ status: "none" });
    await renderPage();
    expect(
      screen.getByText("Đơn chưa được đối soát vào ví"),
    ).toBeInTheDocument();
    expect(screen.getAllByText(/Đơn hàng #o1234567/).length).toBeGreaterThan(0);
  });

  it("another seller's order is not found and nothing is fetched", async () => {
    vi.mocked(loadSellerOrder).mockResolvedValue(
      shippedOrder({ sellerId: "seller-2" }) as never,
    );
    await renderPage();
    expect(notFound).toHaveBeenCalled();
    expect(getOrderStatement).not.toHaveBeenCalled();
  });
});

describe("Order page returns tab", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(getPrincipal).mockReturnValue({
      id: "seller-1",
      scopes: [],
    } as never);
    vi.mocked(getOrderStatement).mockResolvedValue({ status: "none" });
    vi.mocked(getTracking).mockResolvedValue({ status: "waiting" });
    vi.mocked(loadSellerOrder).mockResolvedValue(
      shippedOrder({ status: Status.COMPLETED, paidAt: "" }) as never,
    );
  });

  it("lists the undos of the order with one read", async () => {
    vi.mocked(listOrderUndos).mockResolvedValue({
      ...NO_UNDOS,
      undos: [claim],
    });
    await renderPage("returns");
    expect(listOrderUndos).toHaveBeenCalledTimes(1);
    expect(listOrderUndos).toHaveBeenCalledWith("o1234567-aaaa");
    expect(
      screen.getByRole("button", { name: "Hoàn tiền" }),
    ).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Từ chối" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Đã trả" })).toBeNull();
  });

  it("reads the disputes of the order for the returns tab only", async () => {
    vi.mocked(listOrderUndos).mockResolvedValue(NO_UNDOS);
    await renderPage("returns");
    expect(listOrderDisputes).toHaveBeenCalledTimes(1);
    expect(listOrderDisputes).toHaveBeenCalledWith("o1234567-aaaa");
  });

  it("a failed read of the undos offers nothing", async () => {
    vi.mocked(listOrderUndos).mockResolvedValue({ status: "unavailable" });
    await renderPage("returns");
    expect(
      screen.getByText("Chưa tải được phần hoàn và trả."),
    ).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Thử lại" })).toHaveAttribute(
      "href",
      "/seller/orders/o1234567-aaaa?tab=returns",
    );
    expect(screen.queryByText(/Chưa có yêu cầu/)).toBeNull();
    for (const name of ["Duyệt", "Từ chối", "Hoàn tiền", "Đã trả"]) {
      expect(screen.queryByRole("button", { name })).toBeNull();
    }
    expect(screen.getByText("1 Lê Lợi")).toBeInTheDocument();
    expect(screen.getByText("TRK1")).toBeInTheDocument();
  });
});

describe("Order page parcel", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(getPrincipal).mockReturnValue({
      id: "seller-1",
      scopes: [],
    } as never);
    vi.mocked(getOrderStatement).mockResolvedValue({ status: "none" });
    vi.mocked(getTracking).mockResolvedValue({ status: "waiting" });
    vi.mocked(listOrderUndos).mockResolvedValue(NO_UNDOS);
  });

  it("reads the parcel only in its tab", async () => {
    vi.mocked(loadSellerOrder).mockResolvedValue(shippedOrder() as never);
    (await renderPage()).unmount();
    (await renderPage("returns")).unmount();
    expect(getTracking).not.toHaveBeenCalled();
    (await renderPage("shipment")).unmount();
    expect(getTracking).toHaveBeenCalledWith("o1234567-aaaa");

    vi.mocked(getTracking).mockClear();
    vi.mocked(loadSellerOrder).mockResolvedValue(
      shippedOrder({ trackingNumber: "" }) as never,
    );
    await renderPage("shipment");
    expect(getTracking).not.toHaveBeenCalled();
  });
});
