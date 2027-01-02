import { ShareTargetType } from "@fe-platform/contract/platform/sharing/v1/sharing_pb";
import { revalidatePath } from "next/cache";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { Code, ConnectError } from "@connectrpc/connect";

import { getMyReferral, redeemReferral } from "@/lib/gateway/referral";
import { createShareLink, deleteShareLink } from "@/lib/gateway/sharing";

import {
  createReferralInviteLinkAction,
  deleteShareLinkAction,
  redeemReferralAction,
} from "./actions";

vi.mock("@/lib/gateway/referral", () => ({
  getMyReferral: vi.fn(),
  redeemReferral: vi.fn(),
}));
vi.mock("@/lib/gateway/sharing", () => ({
  createShareLink: vi.fn(),
  deleteShareLink: vi.fn(),
}));

const GENERIC = "Có lỗi xảy ra. Vui lòng tải lại trang và thử lại.";

beforeEach(() => vi.clearAllMocks());

describe("redeemReferralAction", () => {
  it("rejects an empty code without calling the gateway", async () => {
    const res = await redeemReferralAction("  ");
    expect(res.ok).toBe(false);
    expect(redeemReferral).not.toHaveBeenCalled();
  });

  it("redeems and revalidates", async () => {
    vi.mocked(redeemReferral).mockResolvedValue(undefined);
    await expect(redeemReferralAction("GOOD")).resolves.toEqual({ ok: true });
    expect(revalidatePath).toHaveBeenCalledWith("/account/referral");
  });

  it("resolves with the generic message on an unexpected error", async () => {
    vi.mocked(redeemReferral).mockRejectedValue(new Error("invalid code"));
    await expect(redeemReferralAction("BAD")).resolves.toEqual({
      ok: false,
      error: GENERIC,
    });
  });
});

describe("createReferralInviteLinkAction", () => {
  const NO_CODE_FALLBACK = "Không tạo được link mời. Vui lòng thử lại.";

  it("S1 creates the share link for the caller's own code with referral utm", async () => {
    vi.mocked(getMyReferral).mockResolvedValue({
      code: "ABC123",
      invitedCount: 0,
      rewardsTotal: 0,
      pendingXu: 0,
      releasedXu: 0,
    });
    vi.mocked(createShareLink).mockResolvedValue("sh0rt");
    await expect(createReferralInviteLinkAction()).resolves.toEqual({
      ok: true,
      data: { shortCode: "sh0rt" },
    });
    expect(createShareLink).toHaveBeenCalledTimes(1);
    expect(createShareLink).toHaveBeenCalledWith(
      ShareTargetType.REFERRAL,
      "ABC123",
      {
        utm_source: "referral",
        utm_medium: "invite",
      },
    );
  });

  it("S3 resolves with the Vietnamese failure message when CreateShareLink fails", async () => {
    vi.mocked(getMyReferral).mockResolvedValue({
      code: "ABC123",
      invitedCount: 0,
      rewardsTotal: 0,
      pendingXu: 0,
      releasedXu: 0,
    });
    vi.mocked(createShareLink).mockRejectedValue(new Error("boom"));
    await expect(createReferralInviteLinkAction()).resolves.toEqual({
      ok: false,
      error: NO_CODE_FALLBACK,
    });
  });

  it("S2 refuses without calling CreateShareLink when the caller has no code", async () => {
    vi.mocked(getMyReferral).mockResolvedValue({
      code: "",
      invitedCount: 0,
      rewardsTotal: 0,
      pendingXu: 0,
      releasedXu: 0,
    });
    const res = await createReferralInviteLinkAction();
    expect(res.ok).toBe(false);
    expect(createShareLink).not.toHaveBeenCalled();
  });
});

describe("redeemReferralAction refusal and success", () => {
  const FALLBACK =
    "Không thể nhập mã: tài khoản không còn mới, đã có đơn hoàn thành, đã nhập mã hoặc mã là của chính bạn.";

  it("S23 never shows the server's text on FAILED_PRECONDITION", async () => {
    vi.mocked(redeemReferral).mockRejectedValue(
      new ConnectError(
        "cannot redeem your own referral code",
        Code.FailedPrecondition,
      ),
    );
    await expect(redeemReferralAction("ABC123")).resolves.toEqual({
      ok: false,
      error: FALLBACK,
    });
  });

  it("S23 uses the fallback message when FAILED_PRECONDITION carries no reason", async () => {
    vi.mocked(redeemReferral).mockRejectedValue(
      new ConnectError("", Code.FailedPrecondition),
    );
    await expect(redeemReferralAction("ABC123")).resolves.toEqual({
      ok: false,
      error: FALLBACK,
    });
  });

  it("S23 does not revalidate when the redeem is refused", async () => {
    vi.mocked(redeemReferral).mockRejectedValue(
      new ConnectError("", Code.FailedPrecondition),
    );
    await redeemReferralAction("ABC123");
    expect(revalidatePath).not.toHaveBeenCalled();
  });

  it("S24 an accepted redeem resolves ok and revalidates the page", async () => {
    vi.mocked(redeemReferral).mockResolvedValue(undefined);
    await expect(redeemReferralAction("ABC123")).resolves.toEqual({ ok: true });
    expect(redeemReferral).toHaveBeenCalledWith("ABC123");
    expect(revalidatePath).toHaveBeenCalledWith("/account/referral");
  });

  it("tells the buyer that an unknown code does not exist, by code and not by message", async () => {
    vi.mocked(redeemReferral).mockRejectedValue(
      new ConnectError("referral code not found", Code.NotFound),
    );
    await expect(redeemReferralAction("NOT-A-REAL-CODE")).resolves.toEqual({
      ok: false,
      error: "Mã giới thiệu không tồn tại.",
    });
  });

  it("S25 a guest refusal is returned as the generic message", async () => {
    vi.mocked(redeemReferral).mockRejectedValue(
      new ConnectError("authentication required", Code.Unauthenticated),
    );
    await expect(redeemReferralAction("ABC123")).resolves.toEqual({
      ok: false,
      error: GENERIC,
    });
  });
});

describe("deleteShareLinkAction", () => {
  it("deletes the link once and refreshes the page", async () => {
    vi.mocked(deleteShareLink).mockResolvedValue(undefined);
    await expect(deleteShareLinkAction("Ab3dE9x")).resolves.toEqual({
      ok: true,
    });
    expect(deleteShareLink).toHaveBeenCalledTimes(1);
    expect(deleteShareLink).toHaveBeenCalledWith("Ab3dE9x");
    expect(revalidatePath).toHaveBeenCalledWith("/account/referral");
  });

  it("S29 turns a refused delete into a Vietnamese text", async () => {
    for (const [code, error] of [
      [Code.NotFound, "Link này không còn tồn tại."],
      [
        Code.FailedPrecondition,
        "Không thể xóa link mời, vì bạn bè có thể đang dùng.",
      ],
      [Code.Unavailable, GENERIC],
    ] as const) {
      vi.mocked(deleteShareLink).mockRejectedValue(
        new ConnectError("referral:50062 says no", code),
      );
      await expect(deleteShareLinkAction("Ab3dE9x")).resolves.toEqual({
        ok: false,
        error,
      });
    }
  });
});
