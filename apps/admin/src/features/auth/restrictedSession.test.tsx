import { Code, ConnectError } from "@connectrpc/connect";
import { cleanup, render, screen } from "@testing-library/react";
import { cookies } from "next/headers";
import { redirect } from "next/navigation";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { makeClients } from "@/lib/gateway/client";
import { nextTask } from "@/lib/gateway/eval";

import AdminLayout from "@/app/admin/layout";
import LabelPage from "@/app/label/page";
import { loginAction } from "./actions";
import { changePasswordAction } from "./changePasswordActions";

vi.mock("next/navigation", () => ({
  redirect: vi.fn(() => {
    throw new Error("NEXT_REDIRECT");
  }),
  notFound: vi.fn(),
  useRouter: () => ({ refresh: vi.fn(), push: vi.fn() }),
}));
vi.mock("@/lib/gateway/client", () => ({ makeClients: vi.fn() }));
vi.mock("@/lib/gateway/eval", () => ({
  nextTask: vi.fn(),
  submitLabel: vi.fn(),
}));
vi.mock("@/features/eval/labelActions", () => ({ submitLabelAction: vi.fn() }));
vi.mock("@/components/shell/AdminShell", () => ({
  AdminShell: ({ children }: { children: React.ReactNode }) => children,
}));

const changePassword = vi.fn();
const login = vi.fn();

const b64 = (o: object) => Buffer.from(JSON.stringify(o)).toString("base64url");
const jwt = (claims: object) => `h.${b64(claims)}.s`;
const future = () => Math.floor(Date.now() / 1000) + 3600;

async function signIn(scopes: string[], mustChangePassword: boolean) {
  login.mockResolvedValue({
    result: {
      token: jwt({ sub: "u-1", scopes, exp: future() }),
      refreshToken: "R1",
      mustChangePassword,
    },
  });
  const fd = new FormData();
  fd.set("identifier", "lan@example.com");
  fd.set("password", "one-time-pw");
  await expect(loginAction({ ok: false }, fd)).rejects.toThrow("NEXT_REDIRECT");
  vi.mocked(redirect).mockClear();
}

beforeEach(async () => {
  vi.clearAllMocks();
  const jar = await cookies();
  for (const c of jar.getAll()) jar.delete(c.name);
  vi.mocked(makeClients).mockReturnValue({
    auth: { changePassword, login },
  } as never);
  changePassword.mockResolvedValue({});
});
afterEach(cleanup);

describe("restricted is driven by must_change_password, not by empty scopes", () => {
  it("redirects /label to change-password only when the flag is true (Eval admin UI: The labelling screen is unreachable before the change)", async () => {
    await signIn([], true);
    await expect(LabelPage()).rejects.toThrow("NEXT_REDIRECT");
    expect(redirect).toHaveBeenCalledWith("/change-password");
    expect(nextTask).not.toHaveBeenCalled();
  });

  it("shows the forbidden view on /label for a non-restricted account with empty scopes (Eval admin UI: The labelling screen is unreachable before the change)", async () => {
    await signIn([], false);
    render(await LabelPage());
    expect(redirect).not.toHaveBeenCalled();
    expect(screen.getByText("Không có quyền")).toBeTruthy();
    expect(nextTask).not.toHaveBeenCalled();
  });

  it("does not send a non-restricted empty-scope account to change-password from admin pages (Eval admin UI: The labelling screen is unreachable before the change)", async () => {
    await signIn([], false);
    try {
      await AdminLayout({ children: null });
    } catch {
      void 0;
    }
    expect(redirect).not.toHaveBeenCalledWith("/change-password");
    expect(nextTask).not.toHaveBeenCalled();
  });

  it("keeps the session restricted after an identity field error (Eval admin UI: Identity errors show as field errors)", async () => {
    await signIn([], true);
    changePassword.mockRejectedValueOnce(
      new ConnectError("password too short", Code.InvalidArgument),
    );
    const res = await changePasswordAction({
      oldPassword: "one-time-pw",
      newPassword: "abc",
      confirmPassword: "abc",
    });
    expect(res.ok).toBe(false);
    await expect(LabelPage()).rejects.toThrow("NEXT_REDIRECT");
    expect(redirect).toHaveBeenCalledWith("/change-password");
    expect(nextTask).not.toHaveBeenCalled();
  });

  it("keeps the session restricted after PermissionDenied (Eval admin UI: A restricted session cannot change another user's password)", async () => {
    await signIn([], true);
    changePassword.mockRejectedValueOnce(
      new ConnectError("denied", Code.PermissionDenied),
    );
    const res = await changePasswordAction({
      oldPassword: "one-time-pw",
      newPassword: "brand-new-pw",
      confirmPassword: "brand-new-pw",
    });
    expect(res.ok).toBe(false);
    await expect(LabelPage()).rejects.toThrow("NEXT_REDIRECT");
    expect(redirect).toHaveBeenCalledWith("/change-password");
  });
});
