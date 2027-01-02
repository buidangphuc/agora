import {
  GoodwillReason,
  UndoChannel,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
} from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { violations } from "@fe-platform/ui/testing/axe";

import { type QuoteResult, quoteUndoAction } from "@/features/undos/actions";

import { GoodwillRefundForm } from "./GoodwillRefundForm";
import { createGoodwillRefundAction } from "./goodwillActions";

vi.mock("./goodwillActions", () => ({ createGoodwillRefundAction: vi.fn() }));
vi.mock("@/features/undos/actions", () => ({ quoteUndoAction: vi.fn() }));
const toast = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn() }));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => toast,
}));

const quoted = (money: number, xu = 0): QuoteResult => ({
  status: "ok",
  quote: {
    asked: money + xu,
    money,
    xu,
    goods: 0,
    shipping: 0,
    platformVoucher: 0,
    channel: UndoChannel.UNSPECIFIED,
    goodsLeft: 300000,
    shippingLeft: 32000,
  },
});

beforeEach(() => {
  vi.clearAllMocks();
  vi.useFakeTimers();
  vi.mocked(quoteUndoAction).mockImplementation(async (ask) =>
    "goods" in ask
      ? quoted(ask.goods + ask.shipping)
      : { status: "unavailable" },
  );
});
afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

const settle = () => act(() => vi.advanceTimersByTimeAsync(400));

const confirmButton = () =>
  screen.queryByRole("button", { name: "Xác nhận hoàn tiền", hidden: true });

const reviewButton = () => {
  const all = screen.getAllByRole("button", {
    name: "Hoàn tiền",
    hidden: true,
  });
  return all[all.length - 1] as HTMLElement;
};

const press = async (name: string) => {
  await settle();
  await act(async () => {
    const all = screen.getAllByRole("button", { name, hidden: true });
    fireEvent.click(all[all.length - 1] as HTMLElement);
  });
  await settle();
};

const type = (label: RegExp, value: string) =>
  fireEvent.change(screen.getByLabelText(label), { target: { value } });

const reason = (code: GoodwillReason) =>
  fireEvent.change(screen.getByRole("combobox", { hidden: true }), {
    target: { value: String(code) },
  });

const fill = (goods: string, shipping: string, note: string) => {
  type(/Tiền hàng/, goods);
  type(/Phí vận chuyển/, shipping);
  reason(GoodwillReason.LATE_DELIVERY);
  type(/^Ghi chú/, note);
};

const choose = (name: string) =>
  fireEvent.click(screen.getByRole("radio", { name, hidden: true }));

const sentIds = () =>
  vi.mocked(createGoodwillRefundAction).mock.calls.map((c) => c[1]);

const ACCEPTED =
  "Đã chấp nhận hoàn tiền. Khoản hoàn hiện ở trang thanh toán khi hệ thống thanh toán ghi nhận.";

describe("GoodwillRefundForm", () => {
  it("keeps the refund id until it succeeded", async () => {
    vi.mocked(createGoodwillRefundAction)
      .mockResolvedValueOnce({ ok: false, error: "Chưa nhận được kết quả." })
      .mockRejectedValueOnce(new Error("network"))
      .mockResolvedValue({ ok: true, message: ACCEPTED });
    vi.spyOn(console, "error").mockImplementation(() => {});
    render(<GoodwillRefundForm orderId="o1" />);
    await press("Hoàn tiền");
    expect(screen.getByLabelText(/Tiền hàng/)).toHaveValue("0");
    expect(screen.getByLabelText(/Phí vận chuyển/)).toHaveValue("0");
    fill("100000", "32000", "Hàng lỗi");
    choose("Người bán");
    await press("Hoàn tiền");
    expect(screen.getByRole("dialog")).toHaveTextContent("100.000đ tiền hàng");
    expect(screen.getByRole("dialog")).toHaveTextContent(
      "32.000đ phí vận chuyển",
    );
    expect(screen.getByRole("dialog")).toHaveTextContent(
      "Người mua nhận lại132.000đ",
    );
    await press("Xác nhận hoàn tiền");
    expect(screen.getByRole("dialog")).toHaveTextContent(
      "Chưa nhận được kết quả.",
    );
    await press("Xác nhận hoàn tiền");
    expect(screen.getByRole("dialog")).toHaveTextContent(
      "Chưa nhận được kết quả. Vui lòng thử lại ngay trên biểu mẫu này để không hoàn tiền hai lần. Nếu đã đóng, hãy tải lại trang và kiểm tra các lần hoàn tiền trước.",
    );
    await press("Xác nhận hoàn tiền");
    expect(toast.success).toHaveBeenCalledWith(ACCEPTED);
    expect(screen.queryByRole("dialog")).toBeNull();

    await press("Hoàn tiền");
    fill("100000", "0", "Hàng lỗi");
    choose("Người bán");
    await press("Hoàn tiền");
    await press("Xác nhận hoàn tiền");

    const [first, second, third, fourth] = sentIds();
    expect(first).toMatch(/^[A-Za-z0-9._:-]{1,64}$/);
    expect([second, third]).toEqual([first, first]);
    expect(fourth).not.toBe(first);
    expect(createGoodwillRefundAction).toHaveBeenNthCalledWith(
      1,
      "o1",
      first,
      100000,
      32000,
      GoodwillReason.LATE_DELIVERY,
      "Hàng lỗi",
      "seller",
    );
  });

  it("needs a choice of who bears the refund", async () => {
    vi.mocked(createGoodwillRefundAction).mockResolvedValue({
      ok: true,
      message: ACCEPTED,
    });
    render(<GoodwillRefundForm orderId="o1" />);
    await press("Hoàn tiền");
    expect(
      screen.getByRole("group", {
        name: "Ai chịu khoản hoàn này?",
        hidden: true,
      }),
    ).toBeTruthy();
    for (const radio of screen.getAllByRole("radio", { hidden: true })) {
      expect(radio).not.toBeChecked();
    }
    fill("1000", "0", "Hàng lỗi");
    await press("Hoàn tiền");
    expect(screen.getByRole("dialog")).toHaveTextContent(
      "Vui lòng chọn người chịu khoản hoàn.",
    );
    expect(
      screen.queryByRole("button", { name: "Xác nhận hoàn tiền" }),
    ).toBeNull();
    expect(createGoodwillRefundAction).not.toHaveBeenCalled();

    choose("Agora");
    await press("Hoàn tiền");
    expect(screen.getByRole("dialog")).toHaveTextContent(
      "Người chịu khoản hoànAgora",
    );
    await press("Xác nhận hoàn tiền");
    expect(createGoodwillRefundAction).toHaveBeenCalledWith(
      "o1",
      expect.any(String),
      1000,
      0,
      GoodwillReason.LATE_DELIVERY,
      "Hàng lỗi",
      "agora",
    );

    await press("Hoàn tiền");
    for (const radio of screen.getAllByRole("radio", { hidden: true })) {
      expect(radio).not.toBeChecked();
    }
  });

  it("refuses a wrong amount or an empty note", async () => {
    render(<GoodwillRefundForm orderId="o1" />);
    await press("Hoàn tiền");
    for (const amount of ["-1", "1.5", "abc", ""]) {
      for (const [goods, shipping] of [
        [amount, "1000"],
        ["1000", amount],
      ] as const) {
        fill(goods, shipping, "x");
        await press("Hoàn tiền");
        expect(screen.getByRole("dialog")).toHaveTextContent(
          "Số tiền là số đồng nguyên, từ 0 trở lên.",
        );
        expect(
          screen.queryByRole("button", { name: "Xác nhận hoàn tiền" }),
        ).toBeNull();
      }
    }
    fill("0", "0", "x");
    await press("Hoàn tiền");
    expect(screen.getByRole("dialog")).toHaveTextContent(
      "Nhập tiền hàng hoặc phí vận chuyển cần hoàn.",
    );
    fill("0", "1000", "   ");
    reason(GoodwillReason.OTHER);
    await press("Hoàn tiền");
    expect(screen.getByRole("dialog")).toHaveTextContent(
      "Vui lòng nhập ghi chú.",
    );
    expect(createGoodwillRefundAction).not.toHaveBeenCalled();
  });

  it("names what is left and what comes back while typing", async () => {
    vi.mocked(quoteUndoAction).mockImplementation(async () => quoted(900, 100));
    render(<GoodwillRefundForm orderId="o1" />);
    await press("Hoàn tiền");
    const dialog = screen.getByRole("dialog");
    expect(dialog).toHaveTextContent(
      "Còn hoàn được: 300.000đ tiền hàng, 32.000đ phí vận chuyển.",
    );
    expect(dialog).not.toHaveTextContent("Người mua nhận lại");
    expect(quoteUndoAction).toHaveBeenLastCalledWith({
      orderId: "o1",
      goods: 0,
      shipping: 0,
    });
    type(/Tiền hàng/, "1000");
    expect(reviewButton()).toBeDisabled();
    await settle();
    expect(dialog).toHaveTextContent("Người mua nhận lại 900đ và 100 xu.");
    expect(reviewButton()).toBeEnabled();
  });

  it("asks at most once in 400 ms and drops a late answer", async () => {
    let late: (v: QuoteResult) => void = () => {};
    vi.mocked(quoteUndoAction)
      .mockResolvedValueOnce(quoted(0))
      .mockReturnValueOnce(
        new Promise((resolve) => {
          late = resolve;
        }),
      )
      .mockResolvedValue(quoted(5000));
    render(<GoodwillRefundForm orderId="o1" />);
    await press("Hoàn tiền");
    type(/Tiền hàng/, "9");
    await settle();
    type(/Tiền hàng/, "50");
    await act(() => vi.advanceTimersByTimeAsync(100));
    type(/Tiền hàng/, "5000");
    await settle();
    expect(quoteUndoAction).toHaveBeenCalledTimes(3);
    await act(async () => late(quoted(9)));
    expect(screen.getByRole("dialog")).toHaveTextContent(
      "Người mua nhận lại 5.000đ.",
    );
  });

  it("a failed quote is not guessed", async () => {
    vi.mocked(quoteUndoAction).mockResolvedValue({ status: "unavailable" });
    render(<GoodwillRefundForm orderId="o1" />);
    await press("Hoàn tiền");
    fill("1000", "0", "Hàng lỗi");
    choose("Người bán");
    await settle();
    const dialog = screen.getByRole("dialog");
    expect(dialog).toHaveTextContent("Chưa tính được số tiền hoàn.");
    expect(dialog).not.toHaveTextContent("Người mua nhận lại");
    expect(reviewButton()).toBeDisabled();

    vi.mocked(quoteUndoAction).mockResolvedValue({
      status: "refused",
      error: "Đơn chưa gửi và sẽ không còn gì. Hãy hủy đơn.",
    });
    await press("Thử lại");
    expect(dialog).toHaveTextContent("Hãy hủy đơn.");
    expect(reviewButton()).toBeDisabled();
    expect(confirmButton()).toBeNull();
    expect(createGoodwillRefundAction).not.toHaveBeenCalled();
  });

  it("asks again when the call is refused", async () => {
    vi.mocked(createGoodwillRefundAction).mockResolvedValue({
      ok: false,
      stale: true,
      error: "Chỉ còn hoàn được 500đ tiền hàng.",
    });
    render(<GoodwillRefundForm orderId="o1" />);
    await press("Hoàn tiền");
    fill("1000", "0", "Hàng lỗi");
    choose("Người bán");
    await press("Hoàn tiền");
    vi.mocked(quoteUndoAction).mockClear();
    await press("Xác nhận hoàn tiền");
    expect(createGoodwillRefundAction).toHaveBeenCalledTimes(1);
    expect(quoteUndoAction).toHaveBeenCalledTimes(1);
    expect(screen.getByRole("dialog")).toHaveTextContent(
      "Chỉ còn hoàn được 500đ tiền hàng.",
    );
    expect(screen.getByLabelText(/Tiền hàng/)).toHaveValue("1000");
  });

  it("has no axe violations when open", async () => {
    const { baseElement } = render(<GoodwillRefundForm orderId="o1" />);
    await press("Hoàn tiền");
    vi.useRealTimers();
    expect(await violations(baseElement as HTMLElement)).toEqual([]);
  });
});
