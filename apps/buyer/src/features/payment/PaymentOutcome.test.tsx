import { act, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { POLL_INTERVAL_MS, POLL_LIMIT, PaymentOutcome } from "./PaymentOutcome";
import { readAttemptAction } from "./actions";
import type { AttemptOutcome } from "./domain/attemptOutcome";

vi.mock("./actions", () => ({ readAttemptAction: vi.fn() }));

const show = (initial: AttemptOutcome) =>
  render(<PaymentOutcome attemptId="a1" orderId="o1" initial={initial} />);
const heading = (name: string) => screen.getByRole("heading", { name });
const tick = async (n = 1) => {
  for (let i = 0; i < n; i++) {
    await act(() => vi.advanceTimersByTimeAsync(POLL_INTERVAL_MS));
  }
};

beforeEach(() => {
  vi.clearAllMocks();
  vi.useFakeTimers();
});
afterEach(() => vi.useRealTimers());

describe("PaymentOutcome", () => {
  it("shows a success Result with links to the orders and home", () => {
    show("paid");
    expect(heading("Thanh toán thành công")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Xem đơn hàng" })).toHaveAttribute(
      "href",
      "/account/orders",
    );
    expect(
      screen.getByRole("link", { name: "Tiếp tục mua sắm" }),
    ).toHaveAttribute("href", "/");
  });

  it.each([
    ["failed", "Thanh toán thất bại"],
    ["expired", "Phiên thanh toán đã hết hạn"],
    ["replaced", "Phiên thanh toán này đã được thay thế"],
  ] as const)("%s offers to pay again", async (outcome, title) => {
    show(outcome);
    expect(heading(title)).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Thử lại" })).toHaveAttribute(
      "href",
      "/checkout/pay/o1",
    );
    expect(screen.getByRole("link", { name: "Xem đơn hàng" })).toHaveAttribute(
      "href",
      "/account/orders/o1",
    );
    expect(document.body.textContent).not.toContain("đã bị hủy");
    await tick(2);
    expect(readAttemptAction).not.toHaveBeenCalled();
  });

  it.each([
    ["partly", "Một phần đơn hàng đã được thanh toán"],
    ["unused", "Đơn hàng không còn chờ thanh toán"],
  ] as const)("%s says that the rest is returned", (outcome, title) => {
    show(outcome);
    expect(heading(title)).toBeInTheDocument();
    expect(screen.getByText(/sẽ được hoàn lại cho bạn/)).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Thử lại" })).toBeNull();
  });

  it("asks the server until the payment is settled", async () => {
    vi.mocked(readAttemptAction)
      .mockResolvedValueOnce("waiting")
      .mockRejectedValueOnce(new Error("offline"))
      .mockResolvedValueOnce("paid");
    show("waiting");
    expect(heading("Đang chờ kết quả thanh toán")).toBeInTheDocument();
    await tick(2);
    expect(heading("Đang chờ kết quả thanh toán")).toBeInTheDocument();
    await tick();
    expect(heading("Thanh toán thành công")).toBeInTheDocument();
    await tick(3);
    expect(readAttemptAction).toHaveBeenCalledTimes(3);
  });

  it("stops asking after a while and tells the buyer not to pay again", async () => {
    vi.mocked(readAttemptAction).mockResolvedValue("waiting");
    show("waiting");
    await tick(POLL_LIMIT + 5);
    expect(readAttemptAction).toHaveBeenCalledTimes(POLL_LIMIT);
    expect(screen.getByText(/vui lòng không thanh toán lại/)).toBeVisible();
  });
});
