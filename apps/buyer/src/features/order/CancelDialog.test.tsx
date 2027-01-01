import { setupUser } from "@/test/user";
import { UndoChannel } from "@fe-platform/contract/platform/order/v1/order_pb";
import { PaymentMethod } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { violations } from "@fe-platform/ui/testing/axe";
import { render, screen, waitFor, within } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import type { QuoteResult } from "@/lib/gateway/undos";

import { OrderActions } from "./OrderActionButtons";
import { cancelOrderAction } from "./actions";
import { quoteUndoAction } from "./undoActions";

vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn() }) }));
vi.mock("./actions", () => ({
  reorderAction: vi.fn(),
  cancelOrderAction: vi.fn(),
  createReturnRequestAction: vi.fn(),
}));
vi.mock("./undoActions", () => ({ quoteUndoAction: vi.fn() }));
const toast = { success: vi.fn(), error: vi.fn(), info: vi.fn() };
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => toast,
}));

function quoted(
  money: number,
  xu: number,
  channel: UndoChannel,
): QuoteResult {
  return {
    status: "ok",
    quote: {
      asked: money + xu,
      money,
      xu,
      goods: money + xu,
      shipping: 0,
      channel,
      goodsLeft: money + xu,
      shippingLeft: 0,
    },
  };
}

async function openDialog(method = PaymentMethod.MOCK_MOMO) {
  const view = render(
    <OrderActions
      orderId="o1"
      method={method}
      canCancel
      canReturn={false}
    />,
  );
  await setupUser().click(screen.getByRole("button", { name: "Hủy đơn" }));
  return { ...view, dialog: screen.getByRole("dialog") };
}

const confirm = () => screen.getByTestId("cancel-confirm");

beforeEach(() => vi.clearAllMocks());

describe("CancelDialog", () => {
  it("names what comes back", async () => {
    const cases: [QuoteResult, PaymentMethod, string][] = [
      [
        quoted(64800, 35200, UndoChannel.PROVIDER),
        PaymentMethod.MOCK_MOMO,
        "Bạn nhận lại 64.800đ và 35.200 xu.",
      ],
      [
        quoted(0, 5000, UndoChannel.NONE),
        PaymentMethod.COD,
        "Bạn chưa bị thu tiền. 5.000 xu sẽ về tài khoản xu của bạn.",
      ],
      [
        quoted(0, 0, UndoChannel.NONE),
        PaymentMethod.MOCK_MOMO,
        "Agora chưa nhận được thanh toán. Nếu bạn đã trả tiền, tiền sẽ được trả lại đủ.",
      ],
    ];
    for (const [result, method, text] of cases) {
      vi.mocked(quoteUndoAction).mockResolvedValue(result);
      const { dialog, unmount } = await openDialog(method);
      await waitFor(() => expect(confirm()).toBeEnabled());
      expect(dialog).toHaveTextContent(text);
      expect(dialog).not.toHaveTextContent("tồn kho");
      expect(await violations(document.body)).toEqual([]);
      unmount();
    }
    expect(quoteUndoAction).toHaveBeenCalledWith({
      orderId: "o1",
      ask: "cancel",
    });
  });

  it("a failed quote is not guessed", async () => {
    vi.mocked(quoteUndoAction)
      .mockResolvedValueOnce({ status: "unavailable" })
      .mockResolvedValueOnce({ status: "refused", error: "không hủy được" });
    const { dialog } = await openDialog();
    await waitFor(() =>
      expect(dialog).toHaveTextContent("Chưa tính được số tiền hoàn."),
    );
    expect(dialog).not.toHaveTextContent("Bạn nhận lại");
    expect(confirm()).toBeDisabled();
    await setupUser().click(
      within(dialog).getByRole("button", { name: "Thử lại" }),
    );
    await waitFor(() => expect(dialog).toHaveTextContent("không hủy được"));
    expect(confirm()).toBeDisabled();
    expect(cancelOrderAction).not.toHaveBeenCalled();
  });

  it("shows a refused cancel in the dialog and asks the quote again", async () => {
    vi.mocked(quoteUndoAction).mockResolvedValue(
      quoted(64800, 0, UndoChannel.PROVIDER),
    );
    vi.mocked(cancelOrderAction).mockResolvedValue({ ok: false, error: "no" });
    const { dialog } = await openDialog();
    await waitFor(() => expect(confirm()).toBeEnabled());
    await setupUser().click(confirm());
    await waitFor(() => expect(quoteUndoAction).toHaveBeenCalledTimes(2));
    expect(within(dialog).getByRole("alert")).toHaveTextContent("no");
    expect(toast.error).toHaveBeenCalledWith("no");
  });
});
