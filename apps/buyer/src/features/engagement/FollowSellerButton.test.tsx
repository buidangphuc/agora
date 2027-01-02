import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

const { trackEcommerce, followSellerAction, unfollowSellerAction, toast } =
  vi.hoisted(() => ({
    trackEcommerce: vi.fn(),
    followSellerAction: vi.fn(),
    unfollowSellerAction: vi.fn(),
    toast: { success: vi.fn(), error: vi.fn(), info: vi.fn() },
  }));
vi.mock("@fe-platform/analytics", () => ({ trackEcommerce }));
vi.mock("./actions", () => ({ followSellerAction, unfollowSellerAction }));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => toast,
}));

import { FollowSellerButton } from "./FollowSellerButton";

beforeEach(() => vi.clearAllMocks());

describe("FollowSellerButton loop events", () => {
  it("tracks follow_seller on success", async () => {
    followSellerAction.mockResolvedValue({ ok: true });
    render(<FollowSellerButton sellerId="S1" initialFollowing={false} />);
    fireEvent.click(screen.getByRole("button", { name: "+ Theo dõi" }));
    await waitFor(() => expect(trackEcommerce).toHaveBeenCalledTimes(1));
    expect(trackEcommerce).toHaveBeenCalledWith("follow_seller", {
      properties: { seller_id: "S1" },
    });
    expect(followSellerAction).toHaveBeenCalledWith("S1");
    expect(
      screen.getByRole("button", { name: "✓ Đang theo dõi" }),
    ).toBeTruthy();
  });

  it("tracks nothing on unfollow or failure: unfollow", async () => {
    unfollowSellerAction.mockResolvedValue({ ok: true });
    render(<FollowSellerButton sellerId="S1" initialFollowing={true} />);
    fireEvent.click(screen.getByRole("button", { name: "✓ Đang theo dõi" }));
    await waitFor(() => expect(toast.success).toHaveBeenCalled());
    expect(unfollowSellerAction).toHaveBeenCalledWith("S1");
    expect(screen.getByRole("button", { name: "+ Theo dõi" })).toBeTruthy();
    expect(trackEcommerce).not.toHaveBeenCalled();
  });

  it("tracks nothing on unfollow or failure: failed follow rolls back", async () => {
    followSellerAction.mockResolvedValue({ ok: false, message: "no" });
    render(<FollowSellerButton sellerId="S1" initialFollowing={false} />);
    fireEvent.click(screen.getByRole("button", { name: "+ Theo dõi" }));
    await waitFor(() => expect(screen.getByRole("alert")).toBeInTheDocument());
    expect(screen.getByRole("button", { name: "+ Theo dõi" })).toBeTruthy();
    expect(trackEcommerce).not.toHaveBeenCalled();
  });
});

describe("FollowSellerButton size and words", () => {
  it("is 44 px high and shows the shared generic text", async () => {
    followSellerAction.mockResolvedValue({ ok: false });
    render(<FollowSellerButton sellerId="S1" initialFollowing={false} />);
    const button = screen.getByRole("button", { name: "+ Theo dõi" });
    expect(button).toHaveClass("min-h-touch");
    fireEvent.click(button);
    await waitFor(() =>
      expect(
        screen.getByText("Có lỗi xảy ra. Vui lòng tải lại trang và thử lại."),
      ).toBeInTheDocument(),
    );
  });
});
