import { redirect } from "next/navigation";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { changePasswordAction } from "./changePasswordActions";

vi.mock("next/navigation", () => ({
  redirect: vi.fn(() => {
    throw new Error("NEXT_REDIRECT");
  }),
}));
vi.mock("next/headers", () => ({
  headers: vi.fn(async () => new Headers()),
  cookies: vi.fn(async () => ({
    get: () => ({ value: "R1" }),
    set: vi.fn(),
    delete: vi.fn(),
  })),
}));
vi.mock("@/lib/gateway/client", () => ({
  makeClients: () => ({ auth: { changePassword: vi.fn(async () => ({})) } }),
}));
vi.mock("@/lib/gateway/session", () => ({
  getPrincipal: () => ({ id: "s1", name: "s", scopes: [] }),
  getToken: () => "restricted",
}));
vi.mock("@/lib/gateway/refresh", () => ({
  refreshSession: vi.fn(async () => ({
    token: `h.${Buffer.from(
      JSON.stringify({
        scopes: ["listing.read", "voucher.view", "voucher.edit"],
      }),
    ).toString("base64url")}.s`,
    refreshToken: "R2",
  })),
}));

beforeEach(() => vi.clearAllMocks());

describe("after the forced password change", () => {
  it("a voucher member lands on the vouchers", async () => {
    await expect(
      changePasswordAction({
        oldPassword: "one-time-pw",
        newPassword: "brand-new-pw",
        confirmPassword: "brand-new-pw",
      }),
    ).rejects.toThrow("NEXT_REDIRECT");
    expect(redirect).toHaveBeenCalledWith("/admin/vouchers");
  });
});
