import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
} from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { violations } from "@fe-platform/ui/testing/axe";

import { GoodwillRefundForm } from "./GoodwillRefundForm";
import { createGoodwillRefundAction } from "./goodwillActions";

vi.mock("./goodwillActions", () => ({ createGoodwillRefundAction: vi.fn() }));
const toast = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn() }));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => toast,
}));

beforeEach(() => vi.clearAllMocks());
afterEach(cleanup);

const press = (name: string) =>
  act(async () => {
    const all = screen.getAllByRole("button", { name, hidden: true });
    fireEvent.click(all[all.length - 1] as HTMLElement);
  });

const type = (label: RegExp, value: string) =>
  fireEvent.change(screen.getByLabelText(label), { target: { value } });

const fill = (goods: string, shipping: string, note: string) => {
  type(/Tiền hàng/, goods);
  type(/Phí vận chuyển/, shipping);
  type(/Lý do/, note);
};

const choose = (name: string) =>
  fireEvent.click(screen.getByRole("radio", { name, hidden: true }));

const sentIds = () =>
  vi.mocked(createGoodwillRefundAction).mock.calls.map((c) => c[1]);

const ACCEPTED =
  "Đã chấp nhận hoàn tiền. Khoản hoàn hiện ở đây khi hệ thống thanh toán ghi nhận.";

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
    expect(screen.getByRole("dialog")).toHaveTextContent("₫100.000");
    expect(screen.getByRole("dialog")).toHaveTextContent("₫32.000");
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
      "Người chịu khoản hoàn: Agora.",
    );
    await press("Xác nhận hoàn tiền");
    expect(createGoodwillRefundAction).toHaveBeenCalledWith(
      "o1",
      expect.any(String),
      1000,
      0,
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
    await press("Hoàn tiền");
    expect(screen.getByRole("dialog")).toHaveTextContent(
      "Vui lòng nhập lý do hoàn tiền.",
    );
    expect(createGoodwillRefundAction).not.toHaveBeenCalled();
  });

  it("has no axe violations when open", async () => {
    const { baseElement } = render(<GoodwillRefundForm orderId="o1" />);
    await press("Hoàn tiền");
    expect(await violations(baseElement as HTMLElement)).toEqual([]);
  });
});
