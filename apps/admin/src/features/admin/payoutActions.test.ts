import { revalidatePath } from "next/cache";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { resolvePayout } from "@/lib/gateway/payouts";
import { getPrincipal } from "@/lib/gateway/session";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

import { completePayoutAction, rejectPayoutAction } from "./payoutActions";

vi.mock("@/lib/gateway/payouts", () => ({ resolvePayout: vi.fn() }));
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
    scopes: ["payout.decide"],
  });
  vi.mocked(resolvePayout).mockResolvedValue("ok");
});

describe("payout actions", () => {
  it("asks for payout.decide", async () => {
    vi.mocked(getPrincipal).mockReturnValue({
      id: "u1",
      name: "b",
      scopes: ["payout.view", "admin"],
    });
    expect((await completePayoutAction("p1")).ok).toBe(false);
    expect(resolvePayout).not.toHaveBeenCalled();
  });

  it("completes a payout and reloads the list", async () => {
    expect(await completePayoutAction("p1")).toEqual({
      ok: true,
      message: "Đã hoàn tất yêu cầu rút tiền.",
    });
    expect(resolvePayout).toHaveBeenCalledWith("p1", "COMPLETED", "");
    expect(revalidatePath).toHaveBeenCalledWith("/admin/payouts");
  });

  it("rejects a payout with the trimmed reason and reloads the list", async () => {
    expect(await rejectPayoutAction("p1", "  Sai số tài khoản ")).toEqual({
      ok: true,
      message: "Đã từ chối yêu cầu rút tiền.",
    });
    expect(resolvePayout).toHaveBeenCalledWith(
      "p1",
      "REJECTED",
      "Sai số tài khoản",
    );
    expect(revalidatePath).toHaveBeenCalledWith("/admin/payouts");
  });

  it.each(["", "   ", "a".repeat(201)])(
    "refuses a forged reason without a gateway call",
    async (reason) => {
      expect((await rejectPayoutAction("p1", reason)).ok).toBe(false);
      expect(resolvePayout).not.toHaveBeenCalled();
    },
  );

  it("refuses malformed arguments without a gateway call", async () => {
    expect((await completePayoutAction("")).ok).toBe(false);
    expect((await completePayoutAction({} as never)).ok).toBe(false);
    expect((await rejectPayoutAction("p1", null as never)).ok).toBe(false);
    expect(resolvePayout).not.toHaveBeenCalled();
  });

  it("refuses a caller without the permission", async () => {
    vi.mocked(getPrincipal).mockReturnValue({
      id: "u1",
      name: "b",
      scopes: ["listing.write"],
    });
    const want = {
      ok: false,
      error: "Bạn không có quyền thực hiện thao tác này.",
    };
    expect(await completePayoutAction("p1")).toEqual(want);
    expect(await rejectPayoutAction("p1", "x")).toEqual(want);
    expect(resolvePayout).not.toHaveBeenCalled();
  });

  it("sends a guest and an expired session to the login", async () => {
    vi.mocked(resolvePayout).mockResolvedValue("unauthenticated");
    await expect(completePayoutAction("p1")).rejects.toThrow("NEXT_REDIRECT");
    vi.mocked(getPrincipal).mockReturnValue(null);
    await expect(rejectPayoutAction("p1", "x")).rejects.toThrow(
      "NEXT_REDIRECT",
    );
    expect(redirectGuestToLogin).toHaveBeenCalledWith("/admin/payouts");
    expect(resolvePayout).toHaveBeenCalledTimes(1);
  });

  it("reports a payout resolved elsewhere and reloads the list", async () => {
    vi.mocked(resolvePayout).mockResolvedValue("handled");
    expect(await completePayoutAction("p1")).toEqual({
      ok: false,
      handled: true,
      error: "Yêu cầu rút tiền này đã được xử lý.",
    });
    expect(revalidatePath).toHaveBeenCalledWith("/admin/payouts");
  });

  it("reports a short balance and reloads the list", async () => {
    vi.mocked(resolvePayout).mockResolvedValue("balance_short");
    expect(await completePayoutAction("p1")).toEqual({
      ok: false,
      error:
        "Số dư của người bán không đủ cho yêu cầu này, chỉ có thể từ chối.",
    });
    expect(revalidatePath).toHaveBeenCalledWith("/admin/payouts");
  });

  it("reports a seller banned meanwhile and reloads the list", async () => {
    vi.mocked(resolvePayout).mockResolvedValue("seller_banned");
    expect(await completePayoutAction("p1")).toEqual({
      ok: false,
      handled: true,
      error:
        "Người bán vừa bị khoá. Danh sách đã được tải lại, hãy kiểm tra trước khi giải ngân.",
    });
    expect(revalidatePath).toHaveBeenCalledWith("/admin/payouts");
  });

  it("an unavailable audit log keeps the payout pending", async () => {
    vi.mocked(resolvePayout).mockResolvedValue("unavailable");
    expect(await completePayoutAction("p1")).toEqual({
      ok: false,
      error:
        "Hệ thống thanh toán hoặc nhật ký kiểm toán đang gián đoạn. Vui lòng thử lại sau.",
    });
    expect(revalidatePath).not.toHaveBeenCalled();
  });

  it("does not claim a result when none arrived", async () => {
    vi.mocked(resolvePayout).mockResolvedValue("unknown");
    expect(await completePayoutAction("p1")).toEqual({
      ok: false,
      error:
        "Chưa nhận được kết quả. Vui lòng thử lại; gửi lại không xử lý hai lần.",
    });
    expect(revalidatePath).not.toHaveBeenCalled();
  });

  it.each(["forbidden", "refused", "not_found"] as const)(
    "shows an error when the gateway answers %s",
    async (status) => {
      vi.mocked(resolvePayout).mockResolvedValue(status);
      const res = await rejectPayoutAction("p1", "x");
      expect(res).toEqual({ ok: false, error: expect.any(String) });
      expect(revalidatePath).not.toHaveBeenCalled();
    },
  );
});
