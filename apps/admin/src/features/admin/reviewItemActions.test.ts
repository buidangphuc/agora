import { revalidatePath } from "next/cache";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { resolveReviewItem } from "@/lib/gateway/eval";
import { getPrincipal } from "@/lib/gateway/session";

import { resolveReviewItemAction } from "./reviewItemActions";

vi.mock("next/cache", () => ({ revalidatePath: vi.fn() }));
vi.mock("@/lib/gateway/eval", () => ({
  resolveReviewItem: vi.fn(),
  listReviewItems: vi.fn(),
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

// Contract under test (implementer creates src/features/admin/reviewItemActions.ts):
//   "use server"
//   resolveReviewItemAction(itemId, verdict: "pass"|"fail", reason)
//     => { ok: true; message } | { ok: false; error }
//   Calls gateway resolveReviewItem({ itemId, verdict, reason }) at most once.
//   "pass" always sends reason "". "fail" trims the reason, requires it
//   non-blank ("Cần nhập lý do") and at most 2000 code points.
//   FailedPrecondition / not_found => { ok: true, message: "Mục đã được xử lý" }.

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(getPrincipal).mockReturnValue({
    id: "admin-1",
    name: "root",
    scopes: ["eval.admin"],
  });
  vi.mocked(resolveReviewItem).mockResolvedValue({ status: "ok" });
});
afterEach(() => vi.restoreAllMocks());

describe("resolveReviewItemAction", () => {
  it("approves a reply as a pass (Moderation UI: Approve resolves the reply as a pass)", async () => {
    const res = await resolveReviewItemAction("r-1", "pass", "");
    expect(res.ok).toBe(true);
    expect(resolveReviewItem).toHaveBeenCalledTimes(1);
    expect(resolveReviewItem).toHaveBeenCalledWith({
      itemId: "r-1",
      verdict: "pass",
      reason: "",
    });
    expect(revalidatePath).toHaveBeenCalledWith("/admin/listings");
  });

  it("approve never sends a reason (Moderation UI: Approve resolves the reply as a pass)", async () => {
    await resolveReviewItemAction("r-1", "pass", "bỏ qua");
    expect(resolveReviewItem).toHaveBeenCalledWith({
      itemId: "r-1",
      verdict: "pass",
      reason: "",
    });
  });

  it("rejects a reply with a reason (Moderation UI: Reject with a reason resolves the reply as a fail)", async () => {
    const res = await resolveReviewItemAction(
      "r-2",
      "fail",
      "Sai thông tin sản phẩm",
    );
    expect(res.ok).toBe(true);
    expect(resolveReviewItem).toHaveBeenCalledTimes(1);
    expect(resolveReviewItem).toHaveBeenCalledWith({
      itemId: "r-2",
      verdict: "fail",
      reason: "Sai thông tin sản phẩm",
    });
  });

  it.each(["", "   ", "\n\t "])(
    "refuses a reject without a reason %j (Moderation UI: Reject without a reason is refused)",
    async (reason) => {
      const res = await resolveReviewItemAction("r-2", "fail", reason);
      expect(res).toEqual({ ok: false, error: "Cần nhập lý do" });
      expect(resolveReviewItem).not.toHaveBeenCalled();
    },
  );

  it("caps the reason at 2000 code points (Moderation UI: The reason is capped at 2000 code points)", async () => {
    const tooLong = "😀".repeat(2001);
    const over = await resolveReviewItemAction("r-2", "fail", tooLong);
    expect(over.ok).toBe(false);
    expect(resolveReviewItem).not.toHaveBeenCalled();

    const exact = "😀".repeat(2000);
    const ok = await resolveReviewItemAction("r-2", "fail", exact);
    expect(ok.ok).toBe(true);
    expect(resolveReviewItem).toHaveBeenCalledTimes(1);
    expect(resolveReviewItem).toHaveBeenCalledWith({
      itemId: "r-2",
      verdict: "fail",
      reason: exact,
    });
  });

  it.each(["failed_precondition", "not_found"] as const)(
    "drops an already resolved reply on %s (Moderation UI: A reply already resolved elsewhere is dropped)",
    async (status) => {
      vi.mocked(resolveReviewItem).mockResolvedValue({ status });
      const res = await resolveReviewItemAction("r-3", "pass", "");
      expect(res).toEqual({ ok: true, message: "Mục đã được xử lý" });
    },
  );

  it("does not call the gateway for a non-admin (Moderation UI: A labeler or non-admin never sees review items)", async () => {
    vi.mocked(getPrincipal).mockReturnValue({
      id: "l-1",
      name: "lab",
      scopes: ["eval.label"],
    });
    const res = await resolveReviewItemAction("r-1", "pass", "");
    expect(res.ok).toBe(false);
    expect(resolveReviewItem).not.toHaveBeenCalled();
  });
});

describe("the permission of an assistant answer", () => {
  it("asks for eval.admin", async () => {
    vi.mocked(getPrincipal).mockReturnValue({
      id: "s",
      name: "s",
      scopes: ["admin", "moderation.decide"],
    });
    expect((await resolveReviewItemAction("r-1", "pass", "")).ok).toBe(false);
    expect(resolveReviewItem).not.toHaveBeenCalled();
  });
});
