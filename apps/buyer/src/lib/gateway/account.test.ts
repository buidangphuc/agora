import { beforeEach, describe, expect, it, vi } from "vitest";

import { makeClients } from "./client.js";

vi.mock("./client.js", () => ({ makeClients: vi.fn() }));
vi.mock("./session.js", () => ({ getToken: () => "user-access" }));

import {
  confirmEmail,
  getMyAccount,
  requestPasswordReset,
  resendEmailVerification,
  resetPassword,
  setMyEmail,
  updateMyProfile,
} from "./account";

const auth = {
  getMyAccount: vi.fn(),
  setMyEmail: vi.fn(),
  resendEmailVerification: vi.fn(),
  confirmEmail: vi.fn(),
  requestPasswordReset: vi.fn(),
  resetPassword: vi.fn(),
  updateMyProfile: vi.fn(),
};

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(makeClients).mockReturnValue({ auth } as never);
});

describe("account email gateway", () => {
  it("reads both addresses with the caller's session", async () => {
    auth.getMyAccount.mockResolvedValue({
      userId: "u1",
      phone: "+84912345678",
      displayName: "An",
      email: "a@example.com",
      emailVerified: true,
      pendingEmail: "b@example.com",
    });
    await expect(getMyAccount()).resolves.toEqual({
      phone: "+84912345678",
      displayName: "An",
      email: "a@example.com",
      pendingEmail: "b@example.com",
    });
    expect(makeClients).toHaveBeenCalledWith("user-access");
  });

  it("saves the display name with the caller's session", async () => {
    auth.updateMyProfile.mockResolvedValue({ displayName: "An" });
    await expect(updateMyProfile("An")).resolves.toBe("An");
    expect(auth.updateMyProfile).toHaveBeenCalledWith({ displayName: "An" });
    expect(makeClients).toHaveBeenCalledWith("user-access");
  });

  it("propagates a failed read", async () => {
    auth.getMyAccount.mockRejectedValue(new Error("down"));
    await expect(getMyAccount()).rejects.toThrow("down");
  });

  it("sends the change and the resend with the caller's session", async () => {
    await setMyEmail("a@example.com", "pw");
    await resendEmailVerification();
    expect(auth.setMyEmail).toHaveBeenCalledWith({
      email: "a@example.com",
      currentPassword: "pw",
    });
    expect(auth.resendEmailVerification).toHaveBeenCalledWith({});
    expect(vi.mocked(makeClients).mock.calls).toEqual([
      ["user-access"],
      ["user-access"],
    ]);
  });

  it("confirms a link without a session, so a stale one cannot block it", async () => {
    await confirmEmail("tok");
    expect(auth.confirmEmail).toHaveBeenCalledWith({ token: "tok" });
    expect(makeClients).toHaveBeenCalledWith();
  });

  it("asks for a reset and sets the password without a session", async () => {
    await requestPasswordReset("alice");
    await resetPassword("tok", "new-pass");
    expect(auth.requestPasswordReset).toHaveBeenCalledWith({
      identifier: "alice",
    });
    expect(auth.resetPassword).toHaveBeenCalledWith({
      token: "tok",
      newPassword: "new-pass",
    });
    expect(vi.mocked(makeClients).mock.calls).toEqual([[], []]);
  });
});
