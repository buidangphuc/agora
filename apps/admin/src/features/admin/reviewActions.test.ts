import { revalidatePath } from "next/cache";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { hideReview } from "@/lib/gateway/reviews";
import { getPrincipal } from "@/lib/gateway/session";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

import { hideReviewAction } from "./reviewActions";

vi.mock("@/lib/gateway/reviews", () => ({ hideReview: vi.fn() }));
vi.mock("@/lib/gateway/session", () => ({ getPrincipal: vi.fn() }));
vi.mock("@fe-platform/session/guest-guard", () => ({
  redirectGuestToLogin: vi.fn(() => {
    throw new Error("NEXT_REDIRECT");
  }),
}));

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(getPrincipal).mockReturnValue({
    id: "a1",
    name: "root",
    scopes: ["admin"],
  });
  vi.mocked(hideReview).mockResolvedValue("ok");
});

describe("hideReviewAction", () => {
  it("hides with the trimmed reason and reads the list again", async () => {
    expect(await hideReviewAction("r1", "  Spam quảng cáo ")).toEqual({
      ok: true,
      message: "Đã ẩn đánh giá.",
    });
    expect(hideReview).toHaveBeenCalledTimes(1);
    expect(hideReview).toHaveBeenCalledWith("r1", "Spam quảng cáo");
    expect(revalidatePath).toHaveBeenCalledWith("/admin/reviews");
  });

  it("accepts a reason of 500 characters", async () => {
    expect((await hideReviewAction("r1", "a".repeat(500))).ok).toBe(true);
  });

  it.each([
    ["", "Vui lòng nhập lý do ẩn."],
    ["   ", "Vui lòng nhập lý do ẩn."],
    ["a".repeat(501), "Lý do ẩn tối đa 500 ký tự."],
  ])(
    "refuses a reason outside 1 to 500 characters without a gateway call",
    async (reason, error) => {
      expect(await hideReviewAction("r1", reason)).toEqual({
        ok: false,
        error,
      });
      expect(hideReview).not.toHaveBeenCalled();
    },
  );

  it("refuses malformed arguments without a gateway call", async () => {
    expect((await hideReviewAction("", "x")).ok).toBe(false);
    expect((await hideReviewAction({} as never, "x")).ok).toBe(false);
    expect((await hideReviewAction("r1", null as never)).ok).toBe(false);
    expect(hideReview).not.toHaveBeenCalled();
  });

  it("refuses a caller without the admin scope", async () => {
    vi.mocked(getPrincipal).mockReturnValue({
      id: "u1",
      name: "b",
      scopes: ["listing.write"],
    });
    expect(await hideReviewAction("r1", "x")).toEqual({
      ok: false,
      error: "Bạn không có quyền thực hiện thao tác này.",
    });
    expect(hideReview).not.toHaveBeenCalled();
  });

  it("sends a guest and an expired session to the login", async () => {
    vi.mocked(hideReview).mockResolvedValue("unauthenticated");
    await expect(hideReviewAction("r1", "x")).rejects.toThrow("NEXT_REDIRECT");
    vi.mocked(getPrincipal).mockReturnValue(null);
    await expect(hideReviewAction("r1", "x")).rejects.toThrow("NEXT_REDIRECT");
    expect(redirectGuestToLogin).toHaveBeenCalledWith("/admin/reviews");
    expect(hideReview).toHaveBeenCalledTimes(1);
  });

  it.each([
    ["not_found", "Đánh giá không còn tồn tại."],
    ["forbidden", "Bạn không có quyền thực hiện thao tác này."],
    ["unavailable", "Chưa ẩn được đánh giá. Vui lòng thử lại sau."],
    ["invalid", "Dữ liệu không hợp lệ; đánh giá không thay đổi."],
  ] as const)(
    "shows its own text when the gateway answers %s",
    async (status, error) => {
      vi.mocked(hideReview).mockResolvedValue(status);
      expect(await hideReviewAction("r1", "x")).toEqual({ ok: false, error });
      expect(revalidatePath).not.toHaveBeenCalled();
    },
  );

  it("does not log the reason", async () => {
    const spies = (["log", "info", "warn", "error", "debug"] as const).map(
      (m) => vi.spyOn(console, m).mockImplementation(() => {}),
    );
    await hideReviewAction("r1", "BÍ-MẬT-LÝ-DO");
    vi.mocked(hideReview).mockResolvedValue("unavailable");
    await hideReviewAction("r1", "BÍ-MẬT-LÝ-DO");
    for (const spy of spies) {
      expect(JSON.stringify(spy.mock.calls)).not.toContain("BÍ-MẬT-LÝ-DO");
      spy.mockRestore();
    }
  });
});
