import { setupUser } from "@/test/user";
import {
  ReturnReason,
  UndoChannel,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import { violations } from "@fe-platform/ui/testing/axe";
import { act, render, screen, waitFor, within } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import type { QuoteAsk, QuoteResult } from "@/lib/gateway/undos";

import { ReturnRequestModal } from "./ReturnRequestModal";
import { createReturnRequestAction } from "./actions";
import { quoteUndoAction } from "./undoActions";

vi.mock("./actions", () => ({ createReturnRequestAction: vi.fn() }));
vi.mock("./undoActions", () => ({ quoteUndoAction: vi.fn() }));
const toast = { success: vi.fn(), error: vi.fn(), info: vi.fn() };
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => toast,
}));

function quoted(
  asked: number,
  over: Partial<{ money: number; xu: number; channel: UndoChannel }> = {},
): QuoteResult {
  return {
    status: "ok",
    quote: {
      asked,
      money: asked,
      xu: 0,
      goods: asked,
      shipping: 0,
      channel: UndoChannel.PROVIDER,
      goodsLeft: 82396,
      shippingLeft: 0,
      ...over,
    },
  };
}

const answer = async (ask: QuoteAsk) => {
  const amount = ask.ask === "newReturn" ? ask.amount : 0;
  return quoted(amount === 0 ? 82396 : amount);
};

const onClose = vi.fn();
const open = () =>
  render(<ReturnRequestModal isOpen onClose={onClose} orderId="o1" />);
const submit = () => screen.getByTestId("return-submit");
const amount = () => screen.getByTestId("return-amount");
const reason = () => screen.getByTestId("return-reason");

async function ready() {
  await waitFor(() => expect(submit()).toBeEnabled());
}

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(quoteUndoAction).mockImplementation(answer);
});

describe("ReturnRequestModal", () => {
  it("opens with all that is left and names what comes back", async () => {
    vi.mocked(quoteUndoAction).mockResolvedValue(
      quoted(82396, {
        money: 75290,
        xu: 7106,
        channel: UndoChannel.SELLER_CASH,
      }),
    );
    open();
    await ready();
    expect(quoteUndoAction).toHaveBeenCalledWith({
      orderId: "o1",
      ask: "newReturn",
      amount: 0,
    });
    expect(amount()).toHaveValue(82396);
    const dialog = screen.getByRole("dialog");
    expect(dialog).toHaveTextContent("Bạn nhận lại 75.290đ và 7.106 xu.");
    expect(dialog).toHaveTextContent("Người bán trả bạn 75.290đ tiền mặt.");
    expect(dialog).toHaveTextContent("Tối đa 82.396đ");
    expect(await violations(document.body)).toEqual([]);
  });

  it("the quote follows the amount", async () => {
    const waiting = new Map<number, (r: QuoteResult) => void>();
    vi.mocked(quoteUndoAction).mockImplementation(
      (ask) =>
        new Promise((resolve) => {
          waiting.set(ask.ask === "newReturn" ? ask.amount : -1, resolve);
        }),
    );
    open();
    const user = setupUser();
    await waitFor(() => expect(waiting.has(0)).toBe(true));
    expect(submit()).toBeDisabled();
    await user.type(amount(), "82396");
    await waitFor(() => expect(waiting.has(82396)).toBe(true));
    await user.clear(amount());
    await user.type(amount(), "50000");
    await waitFor(() => expect(waiting.has(50000)).toBe(true));
    expect(submit()).toBeDisabled();
    await act(async () => waiting.get(50000)?.(quoted(50000)));
    await act(async () => waiting.get(82396)?.(quoted(82396)));
    await act(async () => waiting.get(0)?.(quoted(82396)));
    expect(amount()).toHaveValue(50000);
    expect(screen.getByRole("dialog")).toHaveTextContent(
      "Bạn nhận lại 50.000đ.",
    );
    expect(submit()).toBeEnabled();
    expect(waiting.has(5)).toBe(false);
  });

  it("a failed quote is not guessed", async () => {
    vi.mocked(quoteUndoAction).mockResolvedValueOnce({ status: "unavailable" });
    open();
    const user = setupUser();
    const dialog = screen.getByRole("dialog");
    await waitFor(() =>
      expect(dialog).toHaveTextContent("Chưa tính được số tiền hoàn."),
    );
    expect(dialog).not.toHaveTextContent("Bạn nhận lại");
    expect(submit()).toBeDisabled();
    await user.click(within(dialog).getByRole("button", { name: "Thử lại" }));
    await ready();
    expect(dialog).toHaveTextContent("Bạn nhận lại 82.396đ.");
  });

  it("blocks an invalid form with inline errors and calls no action", async () => {
    vi.mocked(quoteUndoAction).mockImplementation(async (ask) =>
      ask.ask === "newReturn" && ask.amount > 82396
        ? { status: "refused", error: "vượt quá số tiền còn có thể hoàn" }
        : answer(ask),
    );
    open();
    await ready();
    const user = setupUser();
    await user.click(submit());
    expect(
      screen.getByText("Vui lòng chọn lý do trả hàng."),
    ).toBeInTheDocument();
    await user.clear(amount());
    expect(
      screen.getByText("Số tiền hoàn phải lớn hơn 0."),
    ).toBeInTheDocument();
    expect(submit()).toBeDisabled();
    expect(await violations(document.body)).toEqual([]);
    await user.type(amount(), "90000");
    expect(
      await screen.findByText("vượt quá số tiền còn có thể hoàn"),
    ).toBeInTheDocument();
    expect(submit()).toBeDisabled();
    expect(createReturnRequestAction).not.toHaveBeenCalled();
  });

  it("requires a description for 'other'", async () => {
    vi.mocked(createReturnRequestAction).mockResolvedValue({ ok: true });
    open();
    await ready();
    const user = setupUser();
    await user.selectOptions(reason(), "other");
    await user.click(submit());
    expect(screen.getByText("Vui lòng mô tả lý do.")).toBeInTheDocument();
    await user.type(screen.getByTestId("return-reason-detail"), "hỏng");
    await user.click(submit());
    await waitFor(() =>
      expect(createReturnRequestAction).toHaveBeenCalledWith(
        "o1",
        "hỏng",
        82396,
        ReturnReason.OTHER,
      ),
    );
  });

  it("sends a valid return and closes", async () => {
    let resolve: (v: { ok: true }) => void = () => {};
    vi.mocked(createReturnRequestAction).mockReturnValue(
      new Promise((r) => {
        resolve = r;
      }),
    );
    open();
    await ready();
    const user = setupUser();
    await user.selectOptions(reason(), "defective");
    await user.click(submit());
    await waitFor(() => expect(submit()).toBeDisabled());
    expect(reason()).toBeDisabled();
    expect(amount()).toBeDisabled();
    await act(async () => resolve({ ok: true }));
    expect(createReturnRequestAction).toHaveBeenCalledWith(
      "o1",
      "Sản phẩm bị lỗi / hư hỏng",
      82396,
      ReturnReason.DEFECTIVE,
    );
    expect(toast.success).toHaveBeenCalled();
    expect(onClose).toHaveBeenCalled();
  });

  it("keeps the Modal open and toasts the error when the action fails", async () => {
    vi.mocked(createReturnRequestAction).mockResolvedValue({
      ok: false,
      error: "boom",
    });
    open();
    await ready();
    const user = setupUser();
    await user.selectOptions(reason(), "changed_mind");
    await user.click(submit());
    await waitFor(() => expect(toast.error).toHaveBeenCalledWith("boom"));
    await ready();
    expect(onClose).not.toHaveBeenCalled();
  });

  it("asks again when the call is refused", async () => {
    vi.mocked(createReturnRequestAction).mockResolvedValue({
      ok: false,
      error: "Số tiền hoàn không hợp lệ.",
    });
    open();
    await ready();
    const user = setupUser();
    await user.selectOptions(reason(), "changed_mind");
    await user.click(submit());
    await waitFor(() => expect(quoteUndoAction).toHaveBeenCalledTimes(2));
    expect(
      within(screen.getByRole("dialog")).getByRole("alert"),
    ).toHaveTextContent("Số tiền hoàn không hợp lệ.");
    expect(createReturnRequestAction).toHaveBeenCalledTimes(1);
  });

  it("starts afresh when it is opened again", async () => {
    const view = (isOpen: boolean) => (
      <ReturnRequestModal isOpen={isOpen} onClose={onClose} orderId="o1" />
    );
    const { rerender } = render(view(true));
    await ready();
    const user = setupUser();
    await user.clear(amount());
    await user.type(amount(), "100");
    rerender(view(false));
    rerender(view(true));
    await ready();
    expect(amount()).toHaveValue(82396);
  });

  it("names a refusal once when the next quote is refused too", async () => {
    vi.mocked(quoteUndoAction)
      .mockResolvedValueOnce(quoted(82396))
      .mockResolvedValue({ status: "refused", error: "hết hạn trả hàng" });
    vi.mocked(createReturnRequestAction).mockResolvedValue({
      ok: false,
      error: "hết hạn trả hàng",
    });
    open();
    await ready();
    const user = setupUser();
    await user.selectOptions(reason(), "changed_mind");
    await user.click(submit());
    await waitFor(() => expect(quoteUndoAction).toHaveBeenCalledTimes(2));
    await waitFor(() => expect(submit()).toBeDisabled());
    const dialog = screen.getByRole("dialog");
    await waitFor(() =>
      expect(dialog).not.toHaveTextContent("Đang tính số tiền hoàn…"),
    );
    expect(within(dialog).getAllByText("hết hạn trả hàng")).toHaveLength(1);
  });

  it("announces the quote while it is pending and when it arrives", async () => {
    let resolve: (r: QuoteResult) => void = () => {};
    vi.mocked(quoteUndoAction).mockReturnValue(
      new Promise((r) => {
        resolve = r;
      }),
    );
    open();
    const live = screen
      .getByRole("dialog")
      .querySelector('[aria-live="polite"]');
    expect(live).toHaveTextContent("Đang tính số tiền hoàn…");
    await waitFor(() => expect(quoteUndoAction).toHaveBeenCalled());
    await act(async () => resolve(quoted(82396)));
    expect(live).toHaveTextContent("Bạn nhận lại 82.396đ.");
    expect(live).not.toHaveTextContent("Đang tính");
  });
});
