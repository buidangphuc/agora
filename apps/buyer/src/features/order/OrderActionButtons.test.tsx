import { UndoChannel } from "@fe-platform/contract/platform/order/v1/order_pb";
import { PaymentMethod } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { render, screen, waitFor } from "@testing-library/react";
import React from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { setupUser } from "@/test/user";

import { OrderActions, ReorderButton } from "./OrderActionButtons";
import { ReturnRequestForm } from "./ReturnRequestModal";
import { cancelOrderAction, reorderAction } from "./actions";
import { quoteUndoAction } from "./undoActions";

vi.mock("./actions", () => ({
  cancelOrderAction: vi.fn(),
  reorderAction: vi.fn(),
  createReturnRequestAction: vi.fn(),
}));
vi.mock("./undoActions", () => ({
  quoteUndoAction: vi.fn(async () => ({
    status: "ok",
    quote: {
      asked: 50000,
      money: 50000,
      xu: 0,
      goods: 50000,
      shipping: 0,
      channel: 1,
      goodsLeft: 50000,
      shippingLeft: 0,
      lines: [],
      claimLimit: 50000,
      goodsBlocked: false,
    },
  })),
}));

const push = vi.fn();
vi.mock("next/navigation", () => ({
  useRouter: () => ({ push }),
}));

const toast = { success: vi.fn(), error: vi.fn(), info: vi.fn() };
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => toast,
}));

function deferred<T>() {
  let resolve: (v: T) => void = () => {};
  const promise = new Promise<T>((r) => {
    resolve = r;
  });
  return { promise, resolve };
}

function renderActions(
  props: Partial<React.ComponentProps<typeof OrderActions>> = {},
) {
  return render(
    <ReturnRequestForm orderId="o1">
      <OrderActions
        orderId="o1"
        method={PaymentMethod.COD}
        canCancel
        canReturn={false}
        {...props}
      />
    </ReturnRequestForm>,
  );
}

beforeEach(() => vi.clearAllMocks());

describe("OrderActions reorder", () => {
  it("shows pending, then toasts and goes to the cart", async () => {
    const d = deferred<Awaited<ReturnType<typeof reorderAction>>>();
    vi.mocked(reorderAction).mockReturnValue(d.promise);
    renderActions();
    const user = setupUser();
    await user.click(screen.getByRole("button", { name: "Mua lại" }));

    const button = screen.getByRole("button", { name: "Mua lại" });
    await waitFor(() => expect(button).toBeDisabled());
    expect(button).toHaveAttribute("aria-busy", "true");
    expect(screen.getByRole("button", { name: "Hủy đơn" })).toBeDisabled();

    d.resolve({ ok: true, data: { totalItems: 2 } });
    await waitFor(() => expect(push).toHaveBeenCalledWith("/cart"));
    expect(reorderAction).toHaveBeenCalledWith("o1");
    expect(toast.success).toHaveBeenCalled();
    await waitFor(() => expect(button).toBeEnabled());
  });

  it("toasts the error and stays put on failure", async () => {
    vi.mocked(reorderAction).mockResolvedValue({ ok: false, error: "empty" });
    renderActions();
    const user = setupUser();
    await user.click(screen.getByRole("button", { name: "Mua lại" }));
    await waitFor(() => expect(screen.getByText("empty")).toBeInTheDocument());
    expect(push).not.toHaveBeenCalled();
    expect(screen.getByRole("button", { name: "Mua lại" })).toBeEnabled();
  });

  it("ReorderButton calls the same action", async () => {
    vi.mocked(reorderAction).mockResolvedValue({ ok: true });
    render(<ReorderButton orderId="o9" />);
    const user = setupUser();
    await user.click(screen.getByRole("button", { name: "Mua lại" }));
    await waitFor(() => expect(reorderAction).toHaveBeenCalledWith("o9"));
  });
});

describe("OrderActions with xu", () => {
  const quote = {
    status: "ok" as const,
    quote: {
      asked: 100000,
      money: 64800,
      xu: 35200,
      goods: 80000,
      shipping: 20000,
      channel: UndoChannel.PROVIDER,
      goodsLeft: 80000,
      shippingLeft: 20000,
      lines: [],
      claimLimit: 80000,
      goodsBlocked: false,
    },
  };

  it("names the money and the xu that a cancel gives back", async () => {
    vi.mocked(quoteUndoAction).mockResolvedValueOnce(quote);
    renderActions();
    await setupUser().click(screen.getByRole("button", { name: "Hủy đơn" }));
    await waitFor(() =>
      expect(screen.getByRole("dialog")).toHaveTextContent(
        "Bạn nhận lại 64.800đ và 35.200 xu.",
      ),
    );
  });

  it("limits a return by the order value and names both parts", async () => {
    vi.mocked(quoteUndoAction).mockResolvedValue(quote);
    renderActions({ canCancel: false, canReturn: true });
    await setupUser().click(
      screen.getByRole("button", { name: "Yêu cầu trả hàng" }),
    );
    const dialog = screen.getByRole("dialog");
    const user = setupUser();
    await user.click(screen.getByTestId("return-kind-refund-only"));
    await waitFor(() => expect(dialog).toHaveTextContent("Tối đa 80.000đ"));
    await user.selectOptions(screen.getByTestId("return-reason"), "DEFECTIVE");
    await user.type(screen.getByTestId("return-amount"), "80000");
    await waitFor(() =>
      expect(dialog).toHaveTextContent(
        "Bạn nhận lại 64.800đ và 35.200 xu, dự kiến.",
      ),
    );
  });
});

describe("OrderActions cancel", () => {
  async function openCancel(user: ReturnType<typeof setupUser>) {
    await user.click(screen.getByRole("button", { name: "Hủy đơn" }));
    await waitFor(() =>
      expect(
        screen.getByRole("button", { name: "Xác nhận hủy đơn" }),
      ).toBeEnabled(),
    );
  }

  it("calls cancelOrderAction once, with a pending state, then closes and toasts", async () => {
    const d = deferred<Awaited<ReturnType<typeof cancelOrderAction>>>();
    vi.mocked(cancelOrderAction).mockReturnValue(d.promise);
    renderActions();
    const user = setupUser();
    await openCancel(user);
    expect(screen.getByRole("dialog")).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Xác nhận hủy đơn" }));
    const confirm = screen.getByRole("button", { name: "Xác nhận hủy đơn" });
    await waitFor(() => expect(confirm).toBeDisabled());
    expect(confirm).toHaveAttribute("aria-busy", "true");
    expect(screen.getByRole("button", { name: "Không hủy" })).toBeDisabled();

    // The Modal cannot be dismissed while pending.
    await user.keyboard("{Escape}");
    expect(screen.getByRole("dialog")).toBeInTheDocument();

    d.resolve({ ok: true });
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(cancelOrderAction).toHaveBeenCalledTimes(1);
    expect(cancelOrderAction).toHaveBeenCalledWith("o1", "changed_mind");
    expect(toast.success).toHaveBeenCalled();
  });

  it("keeps the Modal open and enabled when the action fails", async () => {
    vi.mocked(cancelOrderAction).mockResolvedValue({ ok: false, error: "no" });
    renderActions();
    const user = setupUser();
    await openCancel(user);
    await user.click(screen.getByRole("button", { name: "Xác nhận hủy đơn" }));
    await waitFor(() => expect(screen.getByText("no")).toBeInTheDocument());
    expect(screen.getByRole("dialog")).toBeInTheDocument();
    await waitFor(() =>
      expect(
        screen.getByRole("button", { name: "Xác nhận hủy đơn" }),
      ).toBeEnabled(),
    );
  });

  it("the dialog sends the chosen option value, not the label (Order lifecycle: cancel sends the reason code with the label)", async () => {
    vi.mocked(cancelOrderAction).mockResolvedValue({ ok: true });
    renderActions();
    const user = setupUser();
    await openCancel(user);
    await user.selectOptions(
      screen.getByRole("combobox", { name: "Lý do hủy đơn" }),
      "damaged",
    );
    await user.click(screen.getByRole("button", { name: "Xác nhận hủy đơn" }));
    await waitFor(() =>
      expect(cancelOrderAction).toHaveBeenCalledWith("o1", "damaged"),
    );
  });

  it("offers exactly the five buyer reasons (Order lifecycle: an unknown cancel reason is refused before any call)", async () => {
    renderActions();
    const user = setupUser();
    await openCancel(user);
    const select = screen.getByRole("combobox", { name: "Lý do hủy đơn" });
    const values = Array.from(select.querySelectorAll("option")).map(
      (o) => (o as HTMLOptionElement).value,
    );
    expect(values).toEqual([
      "changed_mind",
      "wrong_address",
      "wrong_item",
      "damaged",
      "delivery_delay",
    ]);
  });

  it("a refused cancel keeps the dialog open with the server error (Order lifecycle: a refused cancel keeps the dialog open with the server error)", async () => {
    vi.mocked(cancelOrderAction).mockResolvedValue({
      ok: false,
      error: "đơn hàng đã được giao",
    });
    renderActions();
    const user = setupUser();
    await openCancel(user);
    await user.click(screen.getByRole("button", { name: "Xác nhận hủy đơn" }));
    await waitFor(() =>
      expect(screen.getByText("đơn hàng đã được giao")).toBeInTheDocument(),
    );
    expect(toast.success).not.toHaveBeenCalled();
    expect(screen.getByRole("dialog")).toBeInTheDocument();
    await waitFor(() =>
      expect(
        screen.getByRole("button", { name: "Xác nhận hủy đơn" }),
      ).toBeEnabled(),
    );
  });

  it("does not offer cancel when the order is not cancellable", () => {
    renderActions({ canCancel: false });
    expect(screen.queryByRole("button", { name: "Hủy đơn" })).toBeNull();
  });
});

describe("OrderActions return", () => {
  it("offers a return exactly when it is told to", async () => {
    renderActions({ canReturn: false });
    expect(
      screen.queryByRole("button", { name: "Yêu cầu trả hàng" }),
    ).toBeNull();
    renderActions({ canReturn: true });
    await setupUser().click(
      screen.getByRole("button", { name: "Yêu cầu trả hàng" }),
    );
    expect(screen.getByTestId("return-submit")).toBeInTheDocument();
  });
});
