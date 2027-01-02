import { RefundByHandReason } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { revalidatePath } from "next/cache";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { resolveProviderRefund } from "@/lib/gateway/providerRefunds";
import { getPrincipal } from "@/lib/gateway/session";

import { refundPaidByHandAction, retryRefundAction } from "./refundActions";

vi.mock("@/lib/gateway/providerRefunds", () => ({
  resolveProviderRefund: vi.fn(),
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
    scopes: ["refund.decide"],
  });
  vi.mocked(resolveProviderRefund).mockResolvedValue("ok");
});

const CLOSED = RefundByHandReason.ACCOUNT_CLOSED;
const OTHER = RefundByHandReason.OTHER;

describe("refund actions", () => {
  it("asks for refund.decide", async () => {
    vi.mocked(getPrincipal).mockReturnValue({
      id: "u1",
      name: "b",
      scopes: ["refund.view", "admin"],
    });
    expect((await retryRefundAction("r1")).ok).toBe(false);
    expect(resolveProviderRefund).not.toHaveBeenCalled();
  });

  it("sends the decision and reloads the list", async () => {
    expect((await retryRefundAction("r1")).ok).toBe(true);
    expect(resolveProviderRefund).toHaveBeenCalledWith(
      "r1",
      "RETRY",
      "",
      "",
      undefined,
    );
    expect(
      (await refundPaidByHandAction("r1", CLOSED, " CK 1 ", " FT1 ")).ok,
    ).toBe(true);
    expect(resolveProviderRefund).toHaveBeenLastCalledWith(
      "r1",
      "PAID_BY_HAND",
      "CK 1",
      "FT1",
      CLOSED,
    );
    expect(revalidatePath).toHaveBeenCalledWith("/admin/payouts/refunds");
  });

  it.each(["", "  ", "a".repeat(201)])(
    "needs a valid note to record a payment by hand",
    async (note) => {
      expect((await refundPaidByHandAction("r1", OTHER, note, "FT1")).ok).toBe(
        false,
      );
      expect(resolveProviderRefund).not.toHaveBeenCalled();
    },
  );

  it.each(["", "  ", "a".repeat(65)])(
    "needs a bank reference to record a payment by hand",
    async (reference) => {
      expect(
        (await refundPaidByHandAction("r1", CLOSED, "CK 1", reference)).ok,
      ).toBe(false);
      expect(resolveProviderRefund).not.toHaveBeenCalled();
    },
  );

  it("refuses a caller without the permission and sends a guest to login", async () => {
    vi.mocked(getPrincipal).mockReturnValueOnce({
      id: "u1",
      name: "b",
      scopes: ["listing.write"],
    });
    expect((await retryRefundAction("r1")).ok).toBe(false);
    vi.mocked(getPrincipal).mockReturnValueOnce(null);
    await expect(retryRefundAction("r1")).rejects.toThrow("NEXT_REDIRECT");
    expect(resolveProviderRefund).not.toHaveBeenCalled();
  });

  it.each(["handled", "already_paid"] as const)(
    "reports a refund as handled and leaves the reload to the dialog when it is %s",
    async (status) => {
      vi.mocked(resolveProviderRefund).mockResolvedValue(status);
      expect(
        await refundPaidByHandAction("r1", CLOSED, "CK 1", "FT1"),
      ).toMatchObject({
        ok: false,
        handled: true,
      });
      expect(revalidatePath).not.toHaveBeenCalled();
    },
  );

  it.each(["unavailable", "unknown", "refused", "not_found"] as const)(
    "claims nothing when the answer is %s",
    async (status) => {
      vi.mocked(resolveProviderRefund).mockResolvedValue(status);
      expect(await retryRefundAction("r1")).toEqual({
        ok: false,
        error: expect.any(String),
      });
      expect(revalidatePath).not.toHaveBeenCalled();
    },
  );
});
