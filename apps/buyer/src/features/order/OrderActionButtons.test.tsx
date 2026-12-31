import {
  ReturnKind,
  UndoMoneyState,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import { render, screen, waitFor } from "@testing-library/react";
import React from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { setupUser } from "@/test/user";

import { OrderActions, ReorderButton } from "./OrderActionButtons";
import { ReturnStateProvider } from "./ReturnState";
import {
  cancelOrderAction,
  createReturnRequestAction,
  reorderAction,
} from "./actions";

vi.mock("./actions", () => ({
  cancelOrderAction: vi.fn(),
  reorderAction: vi.fn(),
  createReturnRequestAction: vi.fn(),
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
    <ReturnStateProvider>
      <OrderActions
        orderId="o1"
        orderTotal={50000}
        canCancel
        canReturn={false}
        {...props}
      />
    </ReturnStateProvider>,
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
    await waitFor(() => expect(toast.error).toHaveBeenCalledWith("empty"));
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
  it.each([
    [
      { money: 64800, xu: 35200, paid: true },
      "Bạn nhận lại 64.800đ và 35.200 xu.",
    ],
    [{ money: 0, xu: 90000, paid: true }, "Bạn nhận lại 90.000 xu."],
    [{ money: 64800, xu: 0, paid: true }, "Bạn nhận lại 64.800đ."],
    [{ money: 64800, xu: 35200, paid: false }, "Bạn nhận lại 35.200 xu."],
  ])(
    "names the money and the xu that a cancel gives back: %j",
    async (parts, text) => {
      renderActions(parts);
      await setupUser().click(screen.getByRole("button", { name: "Hủy đơn" }));
      expect(screen.getByRole("dialog")).toHaveTextContent(text);
    },
  );

  it("promises nothing back for an unpaid order without xu", async () => {
    renderActions({ money: 64800, xu: 0, paid: false });
    await setupUser().click(screen.getByRole("button", { name: "Hủy đơn" }));
    expect(screen.getByRole("dialog")).not.toHaveTextContent("Bạn nhận lại");
  });

  it("limits a return by the order value and names both parts", async () => {
    vi.mocked(createReturnRequestAction).mockResolvedValue({
      ok: false,
      error: "x",
    });
    renderActions({
      canCancel: false,
      canReturn: true,
      orderTotal: 100000,
      money: 60000,
      xu: 40000,
      paid: true,
    });
    const user = setupUser();
    await user.click(screen.getByRole("button", { name: "Yêu cầu trả hàng" }));
    const dialog = screen.getByRole("dialog");
    expect(dialog).toHaveTextContent("Tối đa 100.000₫");
    expect(dialog).toHaveTextContent("Bạn nhận lại 60.000đ và 40.000 xu.");
    const amount = screen.getByTestId("return-amount");
    await user.clear(amount);
    await user.type(amount, "50000");
    expect(dialog).toHaveTextContent("Bạn nhận lại 30.000đ và 20.000 xu.");
    await user.selectOptions(screen.getByTestId("return-reason"), "defective");
    await user.clear(amount);
    await user.type(amount, "100001");
    await user.click(screen.getByTestId("return-submit"));
    expect(createReturnRequestAction).not.toHaveBeenCalled();
  });
});

describe("OrderActions cancel", () => {
  async function openCancel(user: ReturnType<typeof setupUser>) {
    await user.click(screen.getByRole("button", { name: "Hủy đơn" }));
  }

  it("calls cancelOrderAction once, with a pending state, then closes and toasts", async () => {
    const d = deferred<Awaited<ReturnType<typeof cancelOrderAction>>>();
    vi.mocked(cancelOrderAction).mockReturnValue(d.promise);
    renderActions();
    const user = setupUser();
    await openCancel(user);
    expect(screen.getByRole("dialog")).toBeInTheDocument();

    await user.click(screen.getByTestId("cancel-confirm"));
    const confirm = screen.getByTestId("cancel-confirm");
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
    await user.click(screen.getByTestId("cancel-confirm"));
    await waitFor(() => expect(toast.error).toHaveBeenCalledWith("no"));
    expect(screen.getByRole("dialog")).toBeInTheDocument();
    expect(screen.getByTestId("cancel-confirm")).toBeEnabled();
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
    await user.click(screen.getByTestId("cancel-confirm"));
    await waitFor(() =>
      expect(cancelOrderAction).toHaveBeenCalledWith("o1", "damaged"),
    );
  });

  it("offers exactly the four buyer reasons (Order lifecycle: an unknown cancel reason is refused before any call)", async () => {
    renderActions();
    const user = setupUser();
    await openCancel(user);
    const select = screen.getByRole("combobox", { name: "Lý do hủy đơn" });
    const values = Array.from(select.querySelectorAll("option")).map(
      (o) => (o as HTMLOptionElement).value,
    );
    expect(values).toEqual([
      "changed_mind",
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
    await user.click(screen.getByTestId("cancel-confirm"));
    await waitFor(() =>
      expect(toast.error).toHaveBeenCalledWith("đơn hàng đã được giao"),
    );
    expect(toast.success).not.toHaveBeenCalled();
    expect(screen.getByRole("dialog")).toBeInTheDocument();
    expect(screen.getByTestId("cancel-confirm")).toBeEnabled();
  });

  it("does not offer cancel when the order is not cancellable", () => {
    renderActions({ canCancel: false });
    expect(screen.queryByRole("button", { name: "Hủy đơn" })).toBeNull();
  });
});

describe("OrderActions return", () => {
  it("is hidden unless the order is eligible", () => {
    renderActions({ canReturn: false });
    expect(
      screen.queryByRole("button", { name: "Yêu cầu trả hàng" }),
    ).toBeNull();
  });

  const goodwill = (refundAmount: number) => ({
    id: "g1",
    orderId: "o1",
    reason: "",
    kind: ReturnKind.REFUND_ONLY as const,
    refundAmount,
    status: 4,
    statusText: "Đã chấp nhận hoàn tiền",
    canEscalate: false,
    autoRefundAt: "",
    cashPart: refundAmount,
    xuPart: 0,
    voucherPart: 0,
    valuedAt: "",
    moneyState: UndoMoneyState.UNSPECIFIED,
  });

  const renderWith = (refundAmount: number) =>
    render(
      <ReturnStateProvider initialReturns={[goodwill(refundAmount)]}>
        <OrderActions
          orderId="o1"
          orderTotal={50000}
          directRefunded={refundAmount}
          canCancel={false}
          canReturn
        />
      </ReturnStateProvider>,
    );

  it("still offers a return for what a goodwill refund left", async () => {
    vi.mocked(createReturnRequestAction).mockResolvedValue({
      ok: false,
      error: "x",
    });
    renderWith(20000);
    const user = setupUser();
    await user.click(screen.getByRole("button", { name: "Yêu cầu trả hàng" }));
    expect(screen.getByTestId("return-amount")).toHaveValue(30000);
    await user.selectOptions(screen.getByTestId("return-reason"), "defective");
    await user.click(screen.getByTestId("return-submit"));
    await waitFor(() =>
      expect(createReturnRequestAction).toHaveBeenCalledWith(
        "o1",
        expect.any(String),
        30000,
        expect.anything(),
      ),
    );
  });

  it("offers no return when a goodwill refund left nothing", () => {
    renderWith(50000);
    expect(
      screen.queryByRole("button", { name: "Yêu cầu trả hàng" }),
    ).toBeNull();
  });

  it("limits an online order to what a goodwill refund left without a row", async () => {
    renderActions({ canReturn: true, directRefunded: 20000 });
    await setupUser().click(
      screen.getByRole("button", { name: "Yêu cầu trả hàng" }),
    );
    expect(screen.getByTestId("return-amount")).toHaveValue(30000);
    expect(screen.getByRole("dialog")).toHaveTextContent("Tối đa 30.000₫");
  });

  it("offers no return on an online order given back in full", () => {
    renderActions({ canReturn: true, directRefunded: 50000 });
    expect(
      screen.queryByRole("button", { name: "Yêu cầu trả hàng" }),
    ).toBeNull();
  });

  it("opens the request Modal, submits, and hides the trigger once a return exists", async () => {
    vi.mocked(createReturnRequestAction).mockResolvedValue({
      ok: true,
      data: {
        id: "r1",
        orderId: "o1",
        reason: "x",
        kind: ReturnKind.GOODS as const,
        refundAmount: 50000,
        status: 1,
        statusText: "Chờ duyệt",
        canEscalate: false,
        autoRefundAt: "",
        cashPart: 0,
        xuPart: 0,
        voucherPart: 0,
        valuedAt: "",
        moneyState: UndoMoneyState.UNSPECIFIED,
      },
    });
    renderActions({ canReturn: true });
    const user = setupUser();
    await user.click(screen.getByRole("button", { name: "Yêu cầu trả hàng" }));
    await user.selectOptions(screen.getByTestId("return-reason"), "defective");
    await user.click(screen.getByTestId("return-submit"));

    await waitFor(() => expect(createReturnRequestAction).toHaveBeenCalled());
    await waitFor(() =>
      expect(
        screen.queryByRole("button", { name: "Yêu cầu trả hàng" }),
      ).toBeNull(),
    );
    expect(toast.success).toHaveBeenCalled();
  });
});
