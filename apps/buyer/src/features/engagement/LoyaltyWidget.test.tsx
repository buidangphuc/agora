import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

const { trackEcommerce, checkInAction, toast } = vi.hoisted(() => ({
  trackEcommerce: vi.fn(),
  checkInAction: vi.fn(),
  toast: { success: vi.fn(), error: vi.fn(), info: vi.fn() },
}));
vi.mock("@fe-platform/analytics", () => ({ trackEcommerce }));
vi.mock("./actions", () => ({ checkInAction }));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => toast,
}));

import { LoyaltyWidget } from "./LoyaltyWidget";

const initial = {
  streak: 2,
  balance: 1200,
  nextExpiryXu: 0,
  nextExpiryDate: "",
};
const result = (streak: number) => ({
  ok: true,
  result: { streak, balance: 1400, earned: 200 },
});

beforeEach(() => vi.clearAllMocks());

describe("LoyaltyWidget loop events", () => {
  it("tracks daily_check_in with streak", async () => {
    checkInAction.mockResolvedValue(result(3));
    render(<LoyaltyWidget initial={initial} />);
    fireEvent.click(screen.getByRole("button", { name: "Điểm danh" }));
    await waitFor(() => expect(trackEcommerce).toHaveBeenCalledTimes(1));
    expect(trackEcommerce).toHaveBeenCalledWith("daily_check_in", {
      properties: { streak: "3" },
    });
  });

  it("omits streak when absent", async () => {
    checkInAction.mockResolvedValue(result(0));
    render(<LoyaltyWidget initial={initial} />);
    fireEvent.click(screen.getByRole("button", { name: "Điểm danh" }));
    await waitFor(() => expect(trackEcommerce).toHaveBeenCalledTimes(1));
    expect(trackEcommerce).toHaveBeenCalledWith("daily_check_in", {});
  });

  it("tracks nothing on failure", async () => {
    checkInAction.mockResolvedValue({ ok: false, message: "already" });
    render(<LoyaltyWidget initial={initial} />);
    fireEvent.click(screen.getByRole("button", { name: "Điểm danh" }));
    await waitFor(() =>
      expect(screen.getByText("already")).toBeInTheDocument(),
    );
    expect(trackEcommerce).not.toHaveBeenCalled();
  });
});

describe("LoyaltyWidget display", () => {
  it("shows streak, balance and the next expiry", () => {
    render(
      <LoyaltyWidget
        initial={{
          ...initial,
          nextExpiryXu: 200,
          nextExpiryDate: "25/12/2027",
        }}
      />,
    );
    expect(screen.getByText("2")).toBeInTheDocument();
    expect(screen.getByText("1.200 xu")).toBeInTheDocument();
    expect(
      screen.getByText("200 xu hết hạn ngày 25/12/2027"),
    ).toBeInTheDocument();
    expect(screen.queryByText(/^\(\+/)).toBeNull();
  });

  it("shows no expiry line when nothing expires", () => {
    render(<LoyaltyWidget initial={initial} />);
    expect(screen.queryByText(/hết hạn/)).toBeNull();
  });

  it("shows the new streak, balance and earned xu after a check-in", async () => {
    checkInAction.mockResolvedValue(result(3));
    render(<LoyaltyWidget initial={initial} />);
    fireEvent.click(screen.getByRole("button", { name: "Điểm danh" }));
    expect(await screen.findByText("1.400 xu")).toBeInTheDocument();
    expect(screen.getByText("3")).toBeInTheDocument();
    expect(screen.getByText("(+200)")).toBeInTheDocument();
  });

  it("says that today is already done and tracks nothing on a second check-in", async () => {
    checkInAction.mockResolvedValue({
      ok: true,
      result: { streak: 2, balance: 1200, earned: 0 },
    });
    render(<LoyaltyWidget initial={initial} />);
    fireEvent.click(screen.getByRole("button", { name: "Điểm danh" }));
    await waitFor(() =>
      expect(toast.info).toHaveBeenCalledWith("Hôm nay bạn đã điểm danh rồi."),
    );
    expect(toast.success).not.toHaveBeenCalled();
    expect(trackEcommerce).not.toHaveBeenCalled();
  });

  it("says that the xu could not be read and shows no zero", async () => {
    checkInAction.mockResolvedValue(result(3));
    render(<LoyaltyWidget initial={null} />);
    expect(screen.getByText("Chưa tải được số xu")).toBeInTheDocument();
    expect(screen.queryByText(/0 xu/)).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Điểm danh" }));
    expect(await screen.findByText("1.400 xu")).toBeInTheDocument();
    expect(screen.queryByText("Chưa tải được số xu")).toBeNull();
  });
});

describe("LoyaltyWidget size", () => {
  it("has a 44 px check-in button", () => {
    render(<LoyaltyWidget initial={initial as never} />);
    expect(screen.getByRole("button", { name: "Điểm danh" })).toHaveClass(
      "min-h-touch",
    );
  });
});
