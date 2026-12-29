import { revalidatePath } from "next/cache";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { refundPayment } from "@/lib/gateway/payments";
import { getPrincipal } from "@/lib/gateway/session";

import { refundPaymentAction } from "./paymentActions";

vi.mock("@/lib/gateway/payments", () => ({ refundPayment: vi.fn() }));
vi.mock("@/lib/gateway/session", () => ({ getPrincipal: vi.fn() }));
vi.mock("@fe-platform/session/guest-guard", () => ({
  redirectGuestToLogin: vi.fn(() => {
    throw new Error("NEXT_REDIRECT");
  }),
}));

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(getPrincipal).mockReturnValue({
    id: "m",
    name: "m",
    scopes: ["payment.refund"],
  });
  vi.mocked(refundPayment).mockResolvedValue("ok");
});

describe("payment actions", () => {
  it("asks for payment.refund", async () => {
    vi.mocked(getPrincipal).mockReturnValueOnce({
      id: "m",
      name: "m",
      scopes: ["payment.view", "admin"],
    });
    expect((await refundPaymentAction("p1", "id-1", 1000, "x")).ok).toBe(false);
    vi.mocked(getPrincipal).mockReturnValueOnce(null);
    await expect(refundPaymentAction("p1", "id-1", 1000, "x")).rejects.toThrow(
      "NEXT_REDIRECT",
    );
    expect(refundPayment).not.toHaveBeenCalled();
  });

  it("refunds with the trimmed reason and reloads the page", async () => {
    expect(await refundPaymentAction("p1", "id-1", 1000, " Lỗi ")).toEqual({
      ok: true,
      message: "Đã hoàn tiền.",
    });
    expect(refundPayment).toHaveBeenCalledWith("p1", "id-1", 1000, "Lỗi");
    expect(revalidatePath).toHaveBeenCalledWith("/admin/payments");
  });

  it("checks the values before a call", async () => {
    const bad: [unknown, unknown, unknown, unknown][] = [
      ["", "id-1", 1000, "x"],
      ["p1", "", 1000, "x"],
      ["p1", "a b", 1000, "x"],
      ["p1", "i".repeat(65), 1000, "x"],
      ["p1", "id-1", 0, "x"],
      ["p1", "id-1", -1, "x"],
      ["p1", "id-1", 1.5, "x"],
      ["p1", "id-1", Number.NaN, "x"],
      ["p1", "id-1", "1000", "x"],
      ["p1", "id-1", 1000, "  "],
      ["p1", "id-1", 1000, "a".repeat(201)],
      ["p1", "id-1", 1000, null],
    ];
    for (const args of bad) {
      const res = await refundPaymentAction(
        ...(args as [string, string, number, string]),
      );
      expect(res.ok).toBe(false);
    }
    expect(refundPayment).not.toHaveBeenCalled();
  });

  it.each([
    ["refused", true],
    ["conflict", true],
    ["invalid", false],
    ["not_found", false],
    ["forbidden", false],
    ["unavailable", false],
    ["unknown", false],
  ] as const)("explains the answer %s", async (status, reloads) => {
    vi.mocked(refundPayment).mockResolvedValue(status);
    const res = await refundPaymentAction("p1", "id-1", 1000, "x");
    expect(res).toMatchObject({ ok: false, error: expect.any(String) });
    expect(revalidatePath).toHaveBeenCalledTimes(reloads ? 1 : 0);
  });

  it("sends an expired session to the login", async () => {
    vi.mocked(refundPayment).mockResolvedValue("unauthenticated");
    await expect(refundPaymentAction("p1", "id-1", 1000, "x")).rejects.toThrow(
      "NEXT_REDIRECT",
    );
  });
});
