import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
} from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { RefundPaymentForm } from "./RefundPaymentForm";
import { refundPaymentAction } from "./paymentActions";

vi.mock("./paymentActions", () => ({ refundPaymentAction: vi.fn() }));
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

const fill = (amount: string, reason: string) => {
  fireEvent.change(screen.getByLabelText(/Số tiền/), {
    target: { value: amount },
  });
  fireEvent.change(screen.getByLabelText(/Lý do/), {
    target: { value: reason },
  });
};

const sentIds = () =>
  vi.mocked(refundPaymentAction).mock.calls.map((c) => c[1]);

describe("RefundPaymentForm", () => {
  it("keeps the refund id until it succeeded", async () => {
    vi.mocked(refundPaymentAction)
      .mockResolvedValueOnce({ ok: false, error: "Chưa nhận được kết quả." })
      .mockRejectedValueOnce(new Error("network"))
      .mockResolvedValue({ ok: true, message: "Đã hoàn tiền." });
    vi.spyOn(console, "error").mockImplementation(() => {});
    render(<RefundPaymentForm paymentId="p1" remainder={500000} />);
    await press("Hoàn tiền");
    fill("100000", "Hàng lỗi");
    await press("Hoàn tiền");
    expect(screen.getByRole("dialog")).toHaveTextContent("₫100.000");
    await press("Xác nhận hoàn tiền");
    expect(screen.getByRole("dialog")).toHaveTextContent(
      "Chưa nhận được kết quả.",
    );
    await press("Xác nhận hoàn tiền");
    expect(screen.getByRole("dialog")).toHaveTextContent(
      "Chưa nhận được kết quả. Vui lòng thử lại ngay trên biểu mẫu này để không hoàn tiền hai lần. Nếu đã đóng, hãy tải lại trang và kiểm tra các lần hoàn tiền trước.",
    );
    await press("Xác nhận hoàn tiền");
    expect(toast.success).toHaveBeenCalledWith("Đã hoàn tiền.");
    expect(screen.queryByRole("dialog")).toBeNull();

    await press("Hoàn tiền");
    fill("100000", "Hàng lỗi");
    await press("Hoàn tiền");
    await press("Xác nhận hoàn tiền");

    const [first, second, third, fourth] = sentIds();
    expect(first).toMatch(/^[A-Za-z0-9._:-]{1,64}$/);
    expect([second, third]).toEqual([first, first]);
    expect(fourth).not.toBe(first);
    expect(refundPaymentAction).toHaveBeenNthCalledWith(
      1,
      "p1",
      first,
      100000,
      "Hàng lỗi",
    );
  });

  it("refuses a wrong amount or an empty reason", async () => {
    render(<RefundPaymentForm paymentId="p1" remainder={500000} />);
    await press("Hoàn tiền");
    for (const amount of ["0", "-1", "1.5", "abc", "", "500001"]) {
      fill(amount, "x");
      await press("Hoàn tiền");
      expect(screen.getByRole("dialog")).toHaveTextContent(
        "Số tiền là số đồng nguyên từ ₫1 đến ₫500.000.",
      );
      expect(
        screen.queryByRole("button", { name: "Xác nhận hoàn tiền" }),
      ).toBeNull();
    }
    fill("500000", "   ");
    await press("Hoàn tiền");
    expect(screen.getByRole("dialog")).toHaveTextContent(
      "Vui lòng nhập lý do hoàn tiền.",
    );
    expect(refundPaymentAction).not.toHaveBeenCalled();
  });
});
