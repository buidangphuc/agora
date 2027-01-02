import { setupUser } from "@/test/user";
import { UndoChannel } from "@fe-platform/contract/platform/order/v1/order_pb";
import { PaymentMethod } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { violations } from "@fe-platform/ui/testing/axe";
import { act, render, screen, waitFor, within } from "@testing-library/react";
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

function quoted(money: number, xu: number, channel: UndoChannel): QuoteResult {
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
      lines: [],
      claimLimit: 0,
      goodsBlocked: false,
    },
  };
}

async function openDialog(method = PaymentMethod.MOCK_MOMO) {
  const view = render(
    <OrderActions orderId="o1" method={method} canCancel canReturn={false} />,
  );
  await setupUser().click(screen.getByRole("button", { name: "Hủy đơn" }));
  return { ...view, dialog: screen.getByRole("dialog") };
}

const confirm = () => screen.getByRole("button", { name: "Xác nhận hủy đơn" });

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
    expect(screen.getByText("no")).toBeInTheDocument();
  });

  it("says in the dialog that no answer came when the cancel throws", async () => {
    vi.spyOn(console, "error").mockImplementation(() => {});
    vi.mocked(quoteUndoAction).mockResolvedValue(
      quoted(64800, 0, UndoChannel.PROVIDER),
    );
    vi.mocked(cancelOrderAction).mockRejectedValue(new Error("offline"));
    const { dialog } = await openDialog();
    await waitFor(() => expect(confirm()).toBeEnabled());
    await setupUser().click(confirm());
    expect(await within(dialog).findByRole("alert")).toHaveTextContent(
      "Chưa nhận được kết quả. Vui lòng thử lại.",
    );
    expect(toast.error).not.toHaveBeenCalled();
  });

  it("names a refusal once when the next quote is refused too", async () => {
    vi.mocked(quoteUndoAction)
      .mockResolvedValueOnce(quoted(64800, 0, UndoChannel.PROVIDER))
      .mockResolvedValue({ status: "refused", error: "không hủy được" });
    vi.mocked(cancelOrderAction).mockResolvedValue({
      ok: false,
      error: "không hủy được",
    });
    const { dialog } = await openDialog();
    await waitFor(() => expect(confirm()).toBeEnabled());
    await setupUser().click(confirm());
    await waitFor(() => expect(quoteUndoAction).toHaveBeenCalledTimes(2));
    await waitFor(() => expect(confirm()).toBeDisabled());
    await waitFor(() =>
      expect(dialog).not.toHaveTextContent("Đang tính số tiền hoàn…"),
    );
    expect(within(dialog).getAllByRole("alert")).toHaveLength(1);
    expect(within(dialog).getByRole("alert")).toHaveTextContent(
      "không hủy được",
    );
  });

  it("starts with the default reason when it is opened again", async () => {
    vi.mocked(quoteUndoAction).mockResolvedValue(
      quoted(64800, 0, UndoChannel.PROVIDER),
    );
    const { dialog } = await openDialog();
    const user = setupUser();
    const select = () => screen.getByRole("combobox") as HTMLSelectElement;
    const initial = select().value;
    const other = Array.from(select().options)
      .map((o) => o.value)
      .find((v) => v !== initial) as string;
    await user.selectOptions(select(), other);
    await user.click(within(dialog).getByRole("button", { name: "Không hủy" }));
    await user.click(screen.getByRole("button", { name: "Hủy đơn" }));
    expect(select().value).toBe(initial);
  });

  it("announces the quote while it is pending and when it arrives", async () => {
    let resolve: (r: QuoteResult) => void = () => {};
    vi.mocked(quoteUndoAction).mockReturnValue(
      new Promise((r) => {
        resolve = r;
      }),
    );
    const { dialog } = await openDialog();
    const live = dialog.querySelector('[aria-live="polite"]');
    expect(live).toHaveTextContent("Đang tính số tiền hoàn…");
    await waitFor(() => expect(quoteUndoAction).toHaveBeenCalled());
    await act(async () => resolve(quoted(64800, 0, UndoChannel.PROVIDER)));
    expect(live).toHaveTextContent("Bạn nhận lại 64.800đ.");
    expect(live).not.toHaveTextContent("Đang tính");
  });
});
