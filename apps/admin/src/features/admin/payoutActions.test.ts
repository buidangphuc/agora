import { revalidatePath } from "next/cache";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { findPayout, resolvePayout } from "@/lib/gateway/payouts";
import { getPrincipal } from "@/lib/gateway/session";
import {
  PayoutFailure,
  PayoutRejectReason,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

import {
  approvePayoutAction,
  failPayoutAction,
  findPayoutAction,
  payPayoutAction,
  rejectPayoutAction,
} from "./payoutActions";
import { payoutRow } from "./testing/payoutRow";

vi.mock("@/lib/gateway/payouts", () => ({
  resolvePayout: vi.fn(),
  findPayout: vi.fn(),
}));
vi.mock("@/lib/gateway/session", () => ({ getPrincipal: vi.fn() }));
vi.mock("@fe-platform/session/guest-guard", () => ({
  redirectGuestToLogin: vi.fn(() => {
    throw new Error("NEXT_REDIRECT");
  }),
}));

const principal = (...scopes: string[]) =>
  vi.mocked(getPrincipal).mockReturnValue({ id: "a1", name: "r", scopes });

const PERM = "Bạn không có quyền thực hiện thao tác này.";
const decide = [
  () => approvePayoutAction("p1"),
  () => payPayoutAction("p1"),
  () => failPayoutAction("p1", PayoutFailure.NOT_SENT),
  () => rejectPayoutAction("p1", PayoutRejectReason.OTHER),
];

beforeEach(() => {
  vi.clearAllMocks();
  principal("payout.decide", "payout.view");
  vi.mocked(resolvePayout).mockResolvedValue("ok");
});

describe("payout actions", () => {
  it("asks for payout.decide", async () => {
    principal("payout.view", "admin");
    for (const act of decide) {
      expect(await act()).toEqual({ ok: false, error: PERM });
    }
    expect(resolvePayout).not.toHaveBeenCalled();
  });

  it.each([
    [
      () => approvePayoutAction("p1"),
      { outcome: "APPROVED", releaseBanned: false },
      "Đã duyệt yêu cầu rút tiền.",
    ],
    [
      () => approvePayoutAction("p1", true),
      { outcome: "APPROVED", releaseBanned: true },
      "Đã duyệt yêu cầu rút tiền.",
    ],
    [
      () => payPayoutAction("p1"),
      { outcome: "COMPLETED" },
      "Đã ghi nhận chuyển tiền.",
    ],
    [
      () => failPayoutAction("p1", PayoutFailure.ACCOUNT_CLOSED),
      { outcome: "FAILED", failure: PayoutFailure.ACCOUNT_CLOSED },
      "Đã ghi nhận chuyển không thành công.",
    ],
    [
      () => failPayoutAction("p1", PayoutFailure.RETURNED_BY_BANK),
      { outcome: "FAILED", failure: PayoutFailure.RETURNED_BY_BANK },
      "Đã ghi nhận ngân hàng trả lại tiền.",
    ],
    [
      () => rejectPayoutAction("p1", PayoutRejectReason.WRONG_ACCOUNT),
      { outcome: "REJECTED", rejectReason: PayoutRejectReason.WRONG_ACCOUNT },
      "Đã từ chối yêu cầu rút tiền.",
    ],
  ] as const)("decides and reloads the list", async (act, sent, message) => {
    expect(await act()).toEqual({ ok: true, message });
    expect(resolvePayout).toHaveBeenCalledWith("p1", sent);
    expect(revalidatePath).toHaveBeenCalledWith("/admin/payouts");
  });

  it("checks the reasons before a call", async () => {
    for (const reason of [0, 7, -1, "NOT_SENT", null]) {
      expect((await failPayoutAction("p1", reason as never)).ok).toBe(false);
    }
    for (const reason of [0, 6, "OTHER", undefined]) {
      expect((await rejectPayoutAction("p1", reason as never)).ok).toBe(false);
    }
    expect((await approvePayoutAction("")).ok).toBe(false);
    expect((await payPayoutAction({} as never)).ok).toBe(false);
    expect(resolvePayout).not.toHaveBeenCalled();
  });

  it("sends a guest and an expired session to the login", async () => {
    vi.mocked(resolvePayout).mockResolvedValue("unauthenticated");
    await expect(payPayoutAction("p1")).rejects.toThrow("NEXT_REDIRECT");
    vi.mocked(getPrincipal).mockReturnValue(null);
    await expect(approvePayoutAction("p1")).rejects.toThrow("NEXT_REDIRECT");
    expect(redirectGuestToLogin).toHaveBeenCalledWith("/admin/payouts");
    expect(resolvePayout).toHaveBeenCalledTimes(1);
  });

  it.each([
    ["handled", "Yêu cầu rút tiền này đã được xử lý."],
    ["changed", "Yêu cầu này đã đổi trạng thái. Danh sách đã được tải lại."],
    ["account_erased", "Tài khoản nhận tiền đã bị xóa, chỉ có thể từ chối."],
    [
      "seller_banned",
      "Người bán vừa bị khoá. Danh sách đã được tải lại, hãy kiểm tra trước khi giải ngân.",
    ],
  ] as const)(
    "reports a payout resolved elsewhere and reloads the list",
    async (status, error) => {
      vi.mocked(resolvePayout).mockResolvedValue(status);
      expect(await approvePayoutAction("p1")).toEqual({
        ok: false,
        handled: true,
        error,
      });
      expect(revalidatePath).toHaveBeenCalledWith("/admin/payouts");
    },
  );

  it("keeps the list when the money is already back", async () => {
    vi.mocked(resolvePayout).mockResolvedValue("money_is_back");
    expect(await payPayoutAction("p1")).toEqual({
      ok: false,
      stale: true,
      error:
        "Khoản này đã được ghi là không thành công. Tiền đã trở lại ví người bán, hoặc nằm ở Agora nếu lúc đó người bán đã xóa tài khoản. Nếu bạn đã chuyển tiền và tiền đã trở lại ví, hãy điều chỉnh ví để trừ lại số tiền này.",
    });
    expect(revalidatePath).not.toHaveBeenCalled();
  });

  it("reports a short balance and reloads the list", async () => {
    vi.mocked(resolvePayout).mockResolvedValue("balance_short");
    expect(await approvePayoutAction("p1")).toEqual({
      ok: false,
      reread: true,
      error:
        "Số dư có thể rút không đủ (tiền đã hoàn hoặc đang bị giữ). Hãy xem ví người bán trước khi từ chối.",
    });
    expect(revalidatePath).toHaveBeenCalledWith("/admin/payouts");
  });

  it("says that nobody decides the own payout", async () => {
    vi.mocked(resolvePayout).mockResolvedValue("forbidden");
    for (const act of decide) {
      expect(await act()).toEqual({
        ok: false,
        error:
          "Bạn không có quyền xử lý yêu cầu này. Không ai được tự xử lý yêu cầu rút tiền của mình; hãy nhờ một nhân viên khác. Nếu đã chuyển tiền, hãy báo cho người đó.",
      });
    }
    expect(revalidatePath).not.toHaveBeenCalled();
  });

  it("an unavailable audit log keeps the payout pending", async () => {
    vi.mocked(resolvePayout).mockResolvedValue("unavailable");
    expect(await approvePayoutAction("p1")).toEqual({
      ok: false,
      error:
        "Hệ thống thanh toán hoặc nhật ký kiểm toán đang gián đoạn. Vui lòng thử lại sau.",
    });
    expect(revalidatePath).not.toHaveBeenCalled();
  });

  it("does not claim a result when none arrived", async () => {
    vi.mocked(resolvePayout).mockResolvedValue("unknown");
    expect(await payPayoutAction("p1")).toEqual({
      ok: false,
      error:
        "Chưa nhận được kết quả. Vui lòng thử lại; gửi lại không xử lý hai lần.",
    });
    expect(revalidatePath).not.toHaveBeenCalled();
  });

  it.each(["not_booked", "refused", "not_found"] as const)(
    "shows an error when the gateway answers %s",
    async (status) => {
      vi.mocked(resolvePayout).mockResolvedValue(status);
      expect(await approvePayoutAction("p1")).toEqual({
        ok: false,
        error: expect.any(String),
      });
      expect(revalidatePath).not.toHaveBeenCalled();
    },
  );
});

const empty = { code: "", rows: null, error: "" };
const search = (code: string) => {
  const form = new FormData();
  form.set("code", code);
  return findPayoutAction(empty, form);
};

describe("findPayoutAction", () => {
  it("searches only with payout.view and a code", async () => {
    principal("payout.decide");
    expect(await search("AGR0TEST0TEST01")).toMatchObject({
      rows: null,
      error: PERM,
    });
    principal("payout.view");
    expect((await search("  ")).codeError).toBe(
      "Vui lòng nhập mã chuyển khoản.",
    );
    expect(await search("ABC")).toEqual({
      code: "",
      rows: null,
      error: "",
      typed: "ABC",
      codeError: "Mã chuyển khoản gồm AGR và 12 chữ cái hoặc chữ số.",
    });
    expect(findPayout).not.toHaveBeenCalled();
  });

  it("reads the code in capital letters", async () => {
    const rows = [payoutRow()];
    vi.mocked(findPayout).mockResolvedValue({
      status: "ok",
      rows,
      nextCursor: "",
    });
    expect(await search(" agr0test0test01 ")).toEqual({
      code: "AGR0TEST0TEST01",
      rows,
      error: "",
    });
    expect(findPayout).toHaveBeenCalledWith("AGR0TEST0TEST01");
  });

  it("tells a failed search and an expired session apart", async () => {
    vi.mocked(findPayout).mockResolvedValue({ status: "unavailable" });
    expect(await search("AGR0TEST0TEST01")).toMatchObject({
      rows: null,
      error: "Chưa tải được kết quả. Vui lòng thử lại.",
    });
    vi.mocked(findPayout).mockResolvedValue({ status: "unauthenticated" });
    await expect(search("AGR0TEST0TEST01")).rejects.toThrow("NEXT_REDIRECT");
    vi.mocked(getPrincipal).mockReturnValue(null);
    await expect(search("AGR0TEST0TEST01")).rejects.toThrow("NEXT_REDIRECT");
  });
});
