import { formatPrice } from "@/components/ui/format";
import { getTracking, listOrderReturns } from "@/lib/gateway/orders";
import { getOrderSettlement } from "@/lib/gateway/payment";
import { getPrincipal } from "@/lib/gateway/session";
import {
  OrderStatus,
  ReturnKind,
  ReturnStatus,
  OrderStatus as Status,
  UndoMoneyState,
} from "@fe-platform/contract/platform/order/v1/order_pb";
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
  listOrderReturns: vi.fn(),
}));
vi.mock("@/lib/gateway/payment", () => ({
  getPayment: vi.fn(),
  getOrderSettlement: vi.fn(),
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
    statusText: "Đang giao",
    totalAmount: 250000,
    xuAmount: 0,
    orderValue: 250000,
    itemsSubtotal: 250000,
    shippingFee: 0,
    paymentMethod: 0,
    paymentMethodText: "COD",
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

describe("Order page settlement card", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(getPrincipal).mockReturnValue({
      id: "seller-1",
      scopes: [],
    } as never);
    vi.mocked(getTracking).mockResolvedValue({ status: "waiting" });
  });

  it("renders the settlement breakdown for the owning seller", async () => {
    vi.mocked(loadSellerOrder).mockResolvedValue(shippedOrder() as never);
    vi.mocked(getOrderSettlement).mockResolvedValue({
      credited: 310000,
      commission: 14000,
      commissionRatePercent: 5,
      commissionReversed: 0,
      refundDeducted: 0,
      xuClawback: 0,
      platformVoucherClawback: 0,
      compensation: 0,
      net: 296000,
    });
    await renderPage();
    expect(getOrderSettlement).toHaveBeenCalledWith("o1234567-aaaa");
    expect(screen.getByText("Đối soát thanh toán")).toBeInTheDocument();
    expect(screen.getByText(formatPrice(296000))).toBeInTheDocument();
  });

  it("settlement error degrades only the card", async () => {
    vi.mocked(loadSellerOrder).mockResolvedValue(shippedOrder() as never);
    vi.mocked(getOrderSettlement).mockRejectedValue(new Error("UNAVAILABLE"));
    await renderPage();
    expect(
      screen.getByText("Không tải được đối soát thanh toán"),
    ).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Thử lại" })).toBeInTheDocument();
    expect(screen.getAllByText(/Đơn hàng #o1234567/).length).toBeGreaterThan(0);
  });

  it("not-settled order shows the not-settled state and the rest of the page", async () => {
    vi.mocked(loadSellerOrder).mockResolvedValue(shippedOrder() as never);
    vi.mocked(getOrderSettlement).mockResolvedValue(null);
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
    vi.mocked(getOrderSettlement).mockResolvedValue(null);
    await renderPage();
    expect(notFound).toHaveBeenCalled();
    expect(getOrderSettlement).not.toHaveBeenCalled();
  });
});

describe("Order page returns tab", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(getPrincipal).mockReturnValue({
      id: "seller-1",
      scopes: [],
    } as never);
    vi.mocked(getTracking).mockResolvedValue({ status: "waiting" });
  });

  it("offers to refund an approved COD return", async () => {
    vi.mocked(loadSellerOrder).mockResolvedValue(
      shippedOrder({ status: Status.COMPLETED, paidAt: "" }) as never,
    );
    vi.mocked(listOrderReturns).mockResolvedValue([
      {
        id: "r1",
        orderId: "o1234567-aaaa",
        reason: "hỏng",
        kind: ReturnKind.GOODS as const,
        refundAmount: 200000,
        status: ReturnStatus.APPROVED,
        statusText: "Đã duyệt",
        canEscalate: false,
        autoRefundAt: "",
        cashPart: 0,
        xuPart: 0,
        voucherPart: 0,
        valuedAt: "",
        moneyState: UndoMoneyState.UNSPECIFIED,
      },
    ]);
    await renderPage("returns");
    expect(
      screen.getByRole("button", { name: "Hoàn tiền" }),
    ).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Từ chối" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Đã trả" })).toBeNull();
  });
});

describe("Order page parcel", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(getPrincipal).mockReturnValue({
      id: "seller-1",
      scopes: [],
    } as never);
    vi.mocked(getTracking).mockResolvedValue({ status: "waiting" });
    vi.mocked(listOrderReturns).mockResolvedValue([]);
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
