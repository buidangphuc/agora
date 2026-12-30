import { revalidatePath } from "next/cache";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { resolveHeldReward } from "@/lib/gateway/referralRewards";
import { getPrincipal } from "@/lib/gateway/session";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

import { resolveReferralRewardAction } from "./referralRewardActions";

vi.mock("@/lib/gateway/referralRewards", () => ({
  resolveHeldReward: vi.fn(),
}));
vi.mock("@/lib/gateway/session", () => ({
  getPrincipal: vi.fn(),
  getToken: vi.fn(),
}));
vi.mock("@fe-platform/session/guest-guard", () => ({
  redirectGuestToLogin: vi.fn(() => {
    throw new Error("NEXT_REDIRECT");
  }),
}));

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(getPrincipal).mockReturnValue({
    id: "admin-1",
    name: "root",
    scopes: ["referral.decide"],
  });
  vi.mocked(resolveHeldReward).mockResolvedValue("ok");
});

describe("resolveReferralRewardAction", () => {
  it("sends a trimmed note once and refreshes the queue", async () => {
    const res = await resolveReferralRewardAction("r1", "VOID", "  Tự mua \n");
    expect(res).toEqual({ ok: true, message: "Đã hủy thưởng." });
    expect(resolveHeldReward).toHaveBeenCalledTimes(1);
    expect(resolveHeldReward).toHaveBeenCalledWith("r1", "VOID", "Tự mua");
    expect(revalidatePath).toHaveBeenCalledWith("/admin/referrals");
  });

  it("says that a released reward still waits for the daily cap", async () => {
    const res = await resolveReferralRewardAction("r1", "RELEASE", "ok");
    expect(res).toEqual({
      ok: true,
      message:
        "Đã duyệt. Thưởng được trả ở lượt kế tiếp, theo giới hạn mỗi ngày.",
    });
  });

  it.each([
    ["", "VOID", "ok", "Dữ liệu không hợp lệ; thưởng không thay đổi."],
    ["r1", "MAYBE", "ok", "Dữ liệu không hợp lệ; thưởng không thay đổi."],
    ["r1", "VOID", "  ", "Vui lòng nhập ghi chú."],
    ["r1", "VOID", "a".repeat(501), "Ghi chú tối đa 500 ký tự."],
  ])("refuses %j %j without a call", async (id, decision, note, error) => {
    const res = await resolveReferralRewardAction(id, decision as "VOID", note);
    expect(res).toEqual({ ok: false, error });
    expect(resolveHeldReward).not.toHaveBeenCalled();
  });

  it.each([
    ["failed_precondition", "Thưởng này đã được xử lý."],
    ["not_found", "Thưởng này không còn tồn tại."],
    ["forbidden", "Bạn không có quyền thực hiện thao tác này."],
    ["invalid", "Dữ liệu không hợp lệ; thưởng không thay đổi."],
    [
      "unavailable",
      "Chưa ghi được nhật ký kiểm toán nên thao tác chưa được thực hiện. Vui lòng thử lại sau.",
    ],
  ] as const)(
    "turns each refusal into a Vietnamese text: %s",
    async (status, error) => {
      vi.mocked(resolveHeldReward).mockResolvedValue(status);
      const res = await resolveReferralRewardAction("r1", "VOID", "ok");
      expect(res).toEqual({ ok: false, error });
    },
  );

  it("refuses a voucher member without a call", async () => {
    vi.mocked(getPrincipal).mockReturnValue({
      id: "s-1",
      name: "staff",
      scopes: ["voucher.view", "voucher.edit"],
    });
    const res = await resolveReferralRewardAction("r1", "VOID", "ok");
    expect(res).toEqual({
      ok: false,
      error: "Bạn không có quyền thực hiện thao tác này.",
    });
    expect(resolveHeldReward).not.toHaveBeenCalled();
  });

  it("sends a guest to the login page", async () => {
    vi.mocked(getPrincipal).mockReturnValue(null);
    await expect(
      resolveReferralRewardAction("r1", "VOID", "ok"),
    ).rejects.toThrow("NEXT_REDIRECT");
    expect(resolveHeldReward).not.toHaveBeenCalled();
  });

  it("sends an expired session to the login page", async () => {
    vi.mocked(resolveHeldReward).mockResolvedValue("unauthenticated");
    await expect(
      resolveReferralRewardAction("r1", "VOID", "ok"),
    ).rejects.toThrow("NEXT_REDIRECT");
    expect(redirectGuestToLogin).toHaveBeenCalledWith("/admin/referrals");
  });
});
