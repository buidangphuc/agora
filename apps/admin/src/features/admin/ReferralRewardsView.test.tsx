import { cleanup, render, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { HeldRewardRow } from "@/lib/gateway/referralRewards";
import { setupUser } from "@/test/user";

import { ReferralRewardsView } from "./ReferralRewardsView";
import { resolveReferralRewardAction } from "./referralRewardActions";

vi.mock("./referralRewardActions", () => ({
  resolveReferralRewardAction: vi.fn(),
}));
const toast = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn() }));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => toast,
}));

const row = (over: Partial<HeldRewardRow> = {}): HeldRewardRow => ({
  id: "rwd-1",
  referrerId: "u-inviter",
  refereeId: "u-invited",
  orderId: "ord-1",
  sellerId: "u-shop",
  orderTotal: 9000,
  amountXu: 10000,
  status: "HELD",
  signals: ["SELF_SHOP", "SMALL_ORDER"],
  createdAt: "2026-12-20T03:00:00.000Z",
  resolution: "",
  resolvedBy: "",
  resolvedAt: "",
  note: "",
  ...over,
});

beforeEach(() => vi.clearAllMocks());
afterEach(cleanup);

describe("ReferralRewardsView", () => {
  it("lists a held reward with its signals in words and links to both users", () => {
    render(
      <ReferralRewardsView
        linkUsers
        canDecide
        rows={[row()]}
        nextCursor="20"
        status="HELD"
      />,
    );
    const line = screen.getByText("ord-1").closest("tr") as HTMLElement;
    expect(
      within(line).getByText("Đơn mua tại chính shop của người mời"),
    ).toBeVisible();
    expect(
      within(line).getByText("Giá trị đơn thấp hơn tiền thưởng"),
    ).toBeVisible();
    expect(within(line).getByText("u-shop")).toBeVisible();
    expect(within(line).getByText("10.000 xu")).toBeVisible();
    expect(line.textContent).toMatch(/9\.000/);
    for (const id of ["u-inviter", "u-invited"]) {
      expect(within(line).getByRole("link", { name: id })).toHaveAttribute(
        "href",
        `/admin/users?query=${id}`,
      );
    }
    expect(screen.getByRole("link", { name: "Trang sau" })).toHaveAttribute(
      "href",
      "/admin/referrals?status=HELD&cursor=20&page=2",
    );
    expect(screen.getByRole("link", { name: "Đã hủy" })).toHaveAttribute(
      "href",
      "/admin/referrals?status=VOID",
    );
  });

  it("names the users without a link for a person without user.view", () => {
    render(
      <ReferralRewardsView
        linkUsers={false}
        canDecide
        rows={[row()]}
        nextCursor=""
        status="HELD"
      />,
    );
    for (const id of ["u-inviter", "u-invited"]) {
      expect(screen.getByText(id)).toBeVisible();
      expect(screen.queryByRole("link", { name: id })).toBeNull();
    }
  });

  it("shows an empty queue", () => {
    render(
      <ReferralRewardsView
        linkUsers
        canDecide
        rows={[]}
        nextCursor=""
        status="HELD"
      />,
    );
    expect(screen.getByText("Không có thưởng nào.")).toBeVisible();
    expect(screen.queryByRole("link", { name: "Trang sau" })).toBeNull();
  });

  it("sends a decision only with a note", async () => {
    const user = setupUser();
    vi.mocked(resolveReferralRewardAction).mockResolvedValue({
      ok: true,
      message: "Đã hủy thưởng.",
    });
    render(
      <ReferralRewardsView
        linkUsers
        canDecide
        rows={[row()]}
        nextCursor=""
        status="HELD"
      />,
    );
    await user.click(screen.getByRole("button", { name: "Hủy thưởng" }));
    const dialog = screen.getByRole("dialog");
    const confirm = within(dialog).getByRole("button", {
      name: "Xác nhận hủy thưởng",
    });
    await user.click(confirm);
    expect(within(dialog).getByText("Vui lòng nhập ghi chú.")).toBeVisible();
    expect(resolveReferralRewardAction).not.toHaveBeenCalled();

    await user.type(within(dialog).getByLabelText(/Ghi chú/), "Tự mua");
    await user.click(confirm);
    expect(resolveReferralRewardAction).toHaveBeenCalledTimes(1);
    expect(resolveReferralRewardAction).toHaveBeenCalledWith(
      "rwd-1",
      "VOID",
      "Tự mua",
    );
    expect(toast.success).toHaveBeenCalledWith("Đã hủy thưởng.");
  });

  it("keeps the dialog open with the refusal", async () => {
    const user = setupUser();
    vi.mocked(resolveReferralRewardAction).mockResolvedValue({
      ok: false,
      error: "Thưởng này đã được xử lý.",
    });
    render(
      <ReferralRewardsView
        linkUsers
        canDecide
        rows={[row()]}
        nextCursor=""
        status="HELD"
      />,
    );
    await user.click(screen.getByRole("button", { name: "Trả thưởng" }));
    const dialog = screen.getByRole("dialog");
    await user.type(within(dialog).getByLabelText(/Ghi chú/), "ok");
    await user.click(
      within(dialog).getByRole("button", { name: "Xác nhận trả thưởng" }),
    );
    expect(within(dialog).getByText("Thưởng này đã được xử lý.")).toBeVisible();
    expect(vi.mocked(resolveReferralRewardAction).mock.calls[0][1]).toBe(
      "RELEASE",
    );
  });

  it("shows the decision of a voided reward and no button", () => {
    render(
      <ReferralRewardsView
        linkUsers
        canDecide
        rows={[
          row({
            status: "VOID",
            resolution: "VOID",
            resolvedBy: "admin-1",
            resolvedAt: "2026-12-21T03:00:00.000Z",
            note: "Tự mua ở shop mình",
          }),
          row({ id: "rwd-2", orderId: "ord-2", status: "VOID" }),
        ]}
        nextCursor=""
        status="VOID"
      />,
    );
    const decided = screen.getByText("ord-1").closest("tr") as HTMLElement;
    expect(within(decided).getByText(/Tự mua ở shop mình/)).toBeVisible();
    expect(within(decided).getByText(/admin-1/)).toBeVisible();
    const returned = screen.getByText("ord-2").closest("tr") as HTMLElement;
    expect(within(returned).getByText("Đơn bị trả hàng")).toBeVisible();
    expect(screen.queryByRole("button")).toBeNull();
  });
});
