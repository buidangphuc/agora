import {
  CaseCloseReason,
  ReturnDecision,
  ReturnRejectReason,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import { revalidatePath } from "next/cache";
import { beforeEach, describe, expect, it, vi } from "vitest";

import {
  closeCashClaim,
  decideReturn,
  forceCancelOrder,
  handOverOrder,
} from "@/lib/gateway/orders";
import { getPrincipal } from "@/lib/gateway/session";

import {
  closeCashClaimAction,
  decideReturnAction,
  forceCancelAction,
  handOverOrderAction,
} from "./actions";

vi.mock("next/cache", () => ({ revalidatePath: vi.fn() }));
vi.mock("@/lib/gateway/orders", () => ({
  handOverOrder: vi.fn(),
  forceCancelOrder: vi.fn(),
  decideReturn: vi.fn(),
  closeCashClaim: vi.fn(),
}));
vi.mock("@/lib/gateway/session", () => ({ getPrincipal: vi.fn() }));
vi.mock("@fe-platform/session/guest-guard", () => ({
  redirectGuestToLogin: vi.fn(() => {
    throw new Error("NEXT_REDIRECT");
  }),
}));

const as = (...scopes: string[]) =>
  vi.mocked(getPrincipal).mockReturnValue({ id: "a1", name: "m", scopes });

beforeEach(() => {
  vi.clearAllMocks();
  as("order.force_cancel", "return.decide");
});

const AGREED = CaseCloseReason.AGREED;

describe("order actions", () => {
  it("reports a cancelled order whose stock release waits", async () => {
    vi.mocked(forceCancelOrder).mockResolvedValue({
      status: "ok",
      released: false,
    });
    expect(await forceCancelAction("o-1")).toEqual({
      ok: true,
      data: {
        message: "Đơn đã được hủy; tồn kho sẽ được hoàn trả sau.",
      },
    });
    expect(revalidatePath).toHaveBeenCalledWith("/admin/orders/o-1");
  });

  it("names the tracking code of a hand-over", async () => {
    as("order.edit");
    vi.mocked(handOverOrder).mockResolvedValue({
      status: "ok",
      trackingNumber: "AGR1",
    });
    expect(await handOverOrderAction("o-1")).toEqual({
      ok: true,
      data: { message: "Đã bàn giao. Mã vận đơn: AGR1." },
    });
    expect(handOverOrder).toHaveBeenCalledWith("o-1");
  });

  it("asks for the permission of the call", async () => {
    as("admin", "order.admin", "order.view");
    expect((await forceCancelAction("o-1")).ok).toBe(false);
    expect((await decideReturnAction("r-1", "approve")).ok).toBe(false);
    expect(forceCancelOrder).not.toHaveBeenCalled();
    expect((await handOverOrderAction("o-1")).ok).toBe(false);
    expect(handOverOrder).not.toHaveBeenCalled();
    expect((await closeCashClaimAction("r-1", AGREED, "lý do")).ok).toBe(false);
    expect(decideReturn).not.toHaveBeenCalled();
    expect(closeCashClaim).not.toHaveBeenCalled();
  });

  it("calls an answered claim a request", async () => {
    vi.mocked(decideReturn).mockResolvedValue({ status: "ok" });
    expect(await decideReturnAction("r-1", "approve")).toEqual({
      ok: true,
      data: { message: "Đã duyệt yêu cầu." },
    });
    expect(
      await decideReturnAction("r-1", "reject", ReturnRejectReason.OTHER),
    ).toEqual({ ok: true, data: { message: "Đã từ chối yêu cầu." } });
    vi.mocked(decideReturn).mockResolvedValue({ status: "not_found" });
    expect(await decideReturnAction("r-1", "approve")).toEqual({
      ok: false,
      error: "Không tìm thấy đơn hoặc yêu cầu này.",
    });
    vi.mocked(decideReturn).mockResolvedValue({ status: "refused" });
    expect(await decideReturnAction("r-1", "approve")).toEqual({
      ok: false,
      error:
        "Trạng thái hiện tại không cho phép thao tác này. Hãy tải lại trang.",
    });
  });

  it("rejects with a reason and never without one", async () => {
    vi.mocked(decideReturn).mockResolvedValue({ status: "ok" });
    expect((await decideReturnAction("r-1", "reject")).ok).toBe(false);
    expect(
      (
        await decideReturnAction(
          "r-1",
          "reject",
          ReturnRejectReason.UNSPECIFIED,
        )
      ).ok,
    ).toBe(false);
    expect(decideReturn).not.toHaveBeenCalled();
    expect(
      (await decideReturnAction("r-1", "reject", ReturnRejectReason.OTHER)).ok,
    ).toBe(true);
    expect(decideReturn).toHaveBeenCalledWith(
      "r-1",
      ReturnDecision.REJECT,
      ReturnRejectReason.OTHER,
    );
  });

  it.each([
    ["approve", ReturnDecision.APPROVE],
    ["refund", ReturnDecision.REFUND_NOW],
  ] as const)("decides a return: %s", async (choice, decision) => {
    vi.mocked(decideReturn).mockResolvedValue({ status: "ok" });
    expect((await decideReturnAction("r-1", choice)).ok).toBe(true);
    expect(decideReturn).toHaveBeenCalledWith("r-1", decision);
  });

  it("closes the cash with the trimmed note", async () => {
    vi.mocked(closeCashClaim).mockResolvedValue({ status: "ok" });
    expect((await closeCashClaimAction("r-1", AGREED, "  lý do ")).ok).toBe(
      true,
    );
    expect(closeCashClaim).toHaveBeenCalledWith("r-1", AGREED, "lý do");
    expect(revalidatePath).toHaveBeenCalledWith("/admin/returns");
  });

  it("sends no close without a note or with a long one", async () => {
    for (const note of ["  ", "a".repeat(501)]) {
      expect(
        (await closeCashClaimAction("r-1", CaseCloseReason.OTHER, note)).ok,
      ).toBe(false);
    }
    for (const code of [CaseCloseReason.UNSPECIFIED, 99 as CaseCloseReason]) {
      expect((await closeCashClaimAction("r-1", code, "x")).ok).toBe(false);
    }
    expect(closeCashClaim).not.toHaveBeenCalled();
  });

  it.each([
    [
      "refused",
      "Trạng thái hiện tại không cho phép thao tác này. Hãy tải lại trang.",
    ],
    ["forbidden", "Bạn không có quyền thực hiện thao tác này."],
  ] as const)("maps a refused cash close: %s", async (status, error) => {
    vi.mocked(closeCashClaim).mockResolvedValue({ status });
    expect(await closeCashClaimAction("r-1", AGREED, "lý do")).toEqual({
      ok: false,
      error,
    });
    expect(revalidatePath).toHaveBeenCalledWith("/admin/returns");
  });
});
