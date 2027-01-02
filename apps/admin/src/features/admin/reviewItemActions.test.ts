import { ReviewRejectReason } from "@fe-platform/contract/platform/eval/v1/eval_pb";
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
//   resolveReviewItemAction(itemId, verdict: "pass"|"fail", code, note)
//     => { ok: true; message } | { ok: false; error }
//   Calls gateway resolveReviewItem({ itemId, verdict, reasonCode, reason }) at most once.
//   "pass" sends no code and no note. "fail" needs a code of the list, trims the
//   note, requires it for OTHER and keeps it at most 500 code points.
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
    const res = await resolveReviewItemAction("r-1", "pass", 0, "");
    expect(res.ok).toBe(true);
    expect(resolveReviewItem).toHaveBeenCalledTimes(1);
    expect(resolveReviewItem).toHaveBeenCalledWith({
      itemId: "r-1",
      verdict: "pass",
      reasonCode: 0,
      reason: "",
    });
    expect(revalidatePath).toHaveBeenCalledWith("/admin/listings");
  });

  it("approve never sends a reason (Moderation UI: Approve resolves the reply as a pass)", async () => {
    await resolveReviewItemAction("r-1", "pass", 3, "bỏ qua");
    expect(resolveReviewItem).toHaveBeenCalledWith({
      itemId: "r-1",
      verdict: "pass",
      reasonCode: 0,
      reason: "",
    });
  });

  it("rejects a reply with a reason (Moderation UI: Reject with a reason resolves the reply as a fail)", async () => {
    const res = await resolveReviewItemAction(
      "r-2",
      "fail",
      ReviewRejectReason.WRONG_FACT,
      " Sai giá ",
    );
    expect(res.ok).toBe(true);
    expect(resolveReviewItem).toHaveBeenCalledTimes(1);
    expect(resolveReviewItem).toHaveBeenCalledWith({
      itemId: "r-2",
      verdict: "fail",
      reasonCode: ReviewRejectReason.WRONG_FACT,
      reason: "Sai giá",
    });
  });

  it.each([0, 99])(
    "refuses a reject with the code %j (Moderation UI: Reject without a reason is refused)",
    async (code) => {
      const res = await resolveReviewItemAction("r-2", "fail", code, "x");
      expect(res.ok).toBe(false);
      expect(resolveReviewItem).not.toHaveBeenCalled();
    },
  );

  it.each(["", "   ", "\n\t "])(
    "refuses Khác without a note %j (Moderation UI: Reject without a reason is refused)",
    async (note) => {
      const res = await resolveReviewItemAction(
        "r-2",
        "fail",
        ReviewRejectReason.OTHER,
        note,
      );
      expect(res).toEqual({ ok: false, error: "Vui lòng nhập ghi chú." });
      expect(resolveReviewItem).not.toHaveBeenCalled();
    },
  );

  it("caps the note at 500 code points (Moderation UI: The reason is capped)", async () => {
    const other = ReviewRejectReason.OTHER;
    const over = "😀".repeat(501);
    expect((await resolveReviewItemAction("r-2", "fail", other, over)).ok).toBe(
      false,
    );
    expect(resolveReviewItem).not.toHaveBeenCalled();

    const exact = "😀".repeat(500);
    expect(
      (await resolveReviewItemAction("r-2", "fail", other, exact)).ok,
    ).toBe(true);
    expect(resolveReviewItem).toHaveBeenCalledTimes(1);
  });

  it.each(["failed_precondition", "not_found"] as const)(
    "drops an already resolved reply on %s (Moderation UI: A reply already resolved elsewhere is dropped)",
    async (status) => {
      vi.mocked(resolveReviewItem).mockResolvedValue({ status });
      const res = await resolveReviewItemAction("r-3", "pass", 0, "");
      expect(res).toEqual({ ok: true, message: "Mục đã được xử lý" });
    },
  );

  it("does not call the gateway for a non-admin (Moderation UI: A labeler or non-admin never sees review items)", async () => {
    vi.mocked(getPrincipal).mockReturnValue({
      id: "l-1",
      name: "lab",
      scopes: ["eval.label"],
    });
    const res = await resolveReviewItemAction("r-1", "pass", 0, "");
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
    expect((await resolveReviewItemAction("r-1", "pass", 0, "")).ok).toBe(
      false,
    );
    expect(resolveReviewItem).not.toHaveBeenCalled();
  });
});
