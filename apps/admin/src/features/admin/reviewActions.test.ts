import { revalidatePath } from "next/cache";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { hideReview, unhideReview } from "@/lib/gateway/reviews";
import { getPrincipal } from "@/lib/gateway/session";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

import { hideReviewAction, unhideReviewAction } from "./reviewActions";

vi.mock("@/lib/gateway/reviews", () => ({
  hideReview: vi.fn(),
  unhideReview: vi.fn(),
}));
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
    scopes: ["review.hide"],
  });
  vi.mocked(hideReview).mockResolvedValue("ok");
  vi.mocked(unhideReview).mockResolvedValue("ok");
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

  it("refuses a caller without review.hide", async () => {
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

describe("unhideReviewAction", () => {
  it("shows the review again with the trimmed reason", async () => {
    expect(await unhideReviewAction("r1", " Ẩn nhầm ")).toEqual({
      ok: true,
      message: "Đã hiện lại đánh giá.",
    });
    expect(unhideReview).toHaveBeenCalledWith("r1", "Ẩn nhầm");
    expect(hideReview).not.toHaveBeenCalled();
    expect(revalidatePath).toHaveBeenCalledWith("/admin/reviews");
  });

  it.each([
    ["  ", "Vui lòng nhập lý do hiện lại."],
    ["a".repeat(501), "Lý do hiện lại tối đa 500 ký tự."],
  ])("refuses to show again without a valid reason", async (reason, error) => {
    expect(await unhideReviewAction("r1", reason)).toEqual({
      ok: false,
      error,
    });
    expect(unhideReview).not.toHaveBeenCalled();
  });

  it("refuses to show again without the admin scope", async () => {
    vi.mocked(getPrincipal).mockReturnValue({
      id: "u1",
      name: "b",
      scopes: ["listing.write"],
    });
    expect((await unhideReviewAction("r1", "x")).ok).toBe(false);
    expect(unhideReview).not.toHaveBeenCalled();
  });

  it("answers a failed unhide with its own text", async () => {
    const log = vi.spyOn(console, "error").mockImplementation(() => {});
    vi.mocked(unhideReview).mockResolvedValue("unavailable");
    expect(await unhideReviewAction("r1", "BÍ-MẬT-LÝ-DO")).toEqual({
      ok: false,
      error: "Chưa hiện lại được đánh giá. Vui lòng thử lại sau.",
    });
    expect(JSON.stringify(log.mock.calls)).not.toContain("BÍ-MẬT-LÝ-DO");
    log.mockRestore();
  });
});

describe("the permission of hiding and showing", () => {
  it("asks for review.hide", async () => {
    for (const scopes of [["admin"], ["review.view"]]) {
      vi.mocked(getPrincipal).mockReturnValue({ id: "s", name: "s", scopes });
      const refused = {
        ok: false,
        error: "Bạn không có quyền thực hiện thao tác này.",
      };
      expect(await hideReviewAction("r1", "x")).toEqual(refused);
      expect(await unhideReviewAction("r1", "x")).toEqual(refused);
    }
    expect(hideReview).not.toHaveBeenCalled();
    expect(unhideReview).not.toHaveBeenCalled();
  });
});
