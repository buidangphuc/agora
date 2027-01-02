import { Code, ConnectError } from "@connectrpc/connect";
import { ErrorInfo } from "@fe-platform/contract/errors";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { cookies } from "next/headers";
import { redirect } from "next/navigation";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { makeClients } from "@/lib/gateway/client";
import { nextTask } from "@/lib/gateway/eval";
import { refreshSession } from "@/lib/gateway/refresh";
import { getPrincipal, getToken } from "@/lib/gateway/session";

import AdminLayout from "@/app/admin/layout";
import ChangePasswordPage from "@/app/change-password/page";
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
vi.mock("@/lib/gateway/refresh", () => ({ refreshSession: vi.fn() }));
vi.mock("@/lib/gateway/session", () => ({
  getPrincipal: vi.fn(),
  getToken: vi.fn(),
}));
vi.mock("@/lib/gateway/eval", () => ({
  nextTask: vi.fn(),
  submitLabel: vi.fn(),
}));
vi.mock("@/features/eval/labelActions", () => ({ submitLabelAction: vi.fn() }));
vi.mock("@/components/shell/AdminShell", () => ({
  AdminShell: ({ children }: { children: React.ReactNode }) => children,
}));

const restricted = { id: "u-l", name: "Labeler", scopes: [] as string[] };
const labeler = { id: "u-l", name: "Labeler", scopes: ["eval.label"] };

const changePassword = vi.fn();
const login = vi.fn();

const b64 = (o: object) => Buffer.from(JSON.stringify(o)).toString("base64url");
const jwt = (claims: object) => `h.${b64(claims)}.s`;
const future = () => Math.floor(Date.now() / 1000) + 3600;

const input = (over: Record<string, string> = {}) => ({
  oldPassword: "one-time-pw",
  newPassword: "brand-new-pw",
  confirmPassword: "brand-new-pw",
  ...over,
});

const fieldsOf = (res: unknown) =>
  Object.keys(
    (res as { fieldErrors?: Record<string, string> }).fieldErrors ?? {},
  );

beforeEach(async () => {
  vi.clearAllMocks();
  vi.mocked(getPrincipal).mockReturnValue(restricted);
  vi.mocked(getToken).mockReturnValue("restricted-token");
  vi.mocked(makeClients).mockReturnValue({
    auth: { changePassword, login },
  } as never);
  changePassword.mockResolvedValue({});
  vi.mocked(refreshSession).mockResolvedValue({
    token: jwt({ sub: "u-l", scopes: ["eval.label"], exp: future() }),
    refreshToken: "R2",
  } as never);
  const jar = await cookies();
  vi.mocked(jar.set).mockClear();
  jar.set("admin_refresh", "R1");
  vi.mocked(jar.set).mockClear();
});
afterEach(cleanup);

describe("first login forced password change", () => {
  it("requires a new password before the labelling screen (Eval admin UI: A first login requires a new password)", async () => {
    const restrictedToken = jwt({ sub: "u-l", scopes: [], exp: future() });
    login.mockResolvedValue({
      result: {
        token: restrictedToken,
        refreshToken: "R1",
        mustChangePassword: true,
      },
    });
    const fd = new FormData();
    fd.set("identifier", "lan@example.com");
    fd.set("password", "one-time-pw");
    fd.set("returnUrl", "/label");
    await expect(loginAction({ ok: false }, fd)).rejects.toThrow(
      "NEXT_REDIRECT",
    );
    expect(redirect).toHaveBeenCalledWith("/change-password");
    expect(changePassword).not.toHaveBeenCalled();

    vi.mocked(redirect).mockClear();
    await expect(changePasswordAction(input())).rejects.toThrow(
      "NEXT_REDIRECT",
    );
    expect(changePassword).toHaveBeenCalledTimes(1);
    expect(changePassword).toHaveBeenCalledWith({
      userId: "u-l",
      oldPassword: "one-time-pw",
      newPassword: "brand-new-pw",
    });
    const jar = await cookies();
    const sessionCall = vi
      .mocked(jar.set)
      .mock.calls.filter((c) => c[0] === "admin_session")
      .at(-1);
    expect(sessionCall).toBeDefined();
    const payload = JSON.parse(
      Buffer.from(
        String(sessionCall?.[1]).split(".")[1],
        "base64url",
      ).toString(),
    );
    expect(payload.scopes).toEqual(["eval.label"]);
    expect(redirect).toHaveBeenCalledWith("/label");
  });

  it("shows the change-password step through the form (Eval admin UI: A first login requires a new password)", async () => {
    const user = userEvent.setup();
    render(await ChangePasswordPage());
    await user.type(screen.getByLabelText(/Mật khẩu hiện tại/), "one-time-pw");
    await user.type(screen.getByLabelText(/^Mật khẩu mới/), "brand-new-pw");
    await user.type(
      screen.getByLabelText(/Xác nhận mật khẩu mới/),
      "brand-new-pw",
    );
    await user.click(screen.getByRole("button", { name: /Đổi mật khẩu/ }));
    await waitFor(() => expect(changePassword).toHaveBeenCalledTimes(1));
    expect(changePassword).toHaveBeenCalledWith({
      userId: "u-l",
      oldPassword: "one-time-pw",
      newPassword: "brand-new-pw",
    });
  });

  it("refuses mismatched or reused password (Eval admin UI: A mismatched or reused password is refused before calling)", async () => {
    const mismatch = await changePasswordAction(
      input({ confirmPassword: "different-pw" }),
    );
    expect(mismatch.ok).toBe(false);
    expect(fieldsOf(mismatch)).toContain("confirmPassword");

    const reused = await changePasswordAction(
      input({ newPassword: "one-time-pw", confirmPassword: "one-time-pw" }),
    );
    expect(reused.ok).toBe(false);
    expect(fieldsOf(reused)).toContain("newPassword");

    expect(changePassword).not.toHaveBeenCalled();
    expect(redirect).not.toHaveBeenCalled();
  });

  it("shows a field error in the form for a mismatch (Eval admin UI: A mismatched or reused password is refused before calling)", async () => {
    const user = userEvent.setup();
    render(await ChangePasswordPage());
    await user.type(screen.getByLabelText(/Mật khẩu hiện tại/), "one-time-pw");
    await user.type(screen.getByLabelText(/^Mật khẩu mới/), "brand-new-pw");
    await user.type(screen.getByLabelText(/Xác nhận mật khẩu mới/), "other-pw");
    await user.click(screen.getByRole("button", { name: /Đổi mật khẩu/ }));
    expect(await screen.findByRole("alert")).toBeTruthy();
    expect(changePassword).not.toHaveBeenCalled();
  });

  it("shows identity errors as field errors (Eval admin UI: Identity errors show as field errors)", async () => {
    changePassword.mockRejectedValueOnce(
      new ConnectError("password too short", Code.InvalidArgument),
    );
    const policy = await changePasswordAction(input());
    expect(changePassword).toHaveBeenCalledTimes(1);
    expect(policy.ok).toBe(false);
    expect(fieldsOf(policy)).toEqual(["newPassword"]);

    changePassword.mockRejectedValueOnce(
      new ConnectError("refused", Code.PermissionDenied, undefined, [
        new ErrorInfo({
          domain: "identity",
          reason: "CURRENT_PASSWORD_WRONG",
        }),
      ]),
    );
    const wrongOld = await changePasswordAction(input());
    expect(wrongOld.ok).toBe(false);
    expect(fieldsOf(wrongOld)).toEqual(["oldPassword"]);

    const jar = await cookies();
    expect(jar.set).not.toHaveBeenCalled();
    expect(redirect).not.toHaveBeenCalled();
    expect(refreshSession).not.toHaveBeenCalled();
  });

  it.each(["abc", "a".repeat(73)])(
    "refuses a password of a wrong length without a call",
    async (newPassword) => {
      const res = await changePasswordAction(
        input({ newPassword, confirmPassword: newPassword }),
      );
      expect(fieldsOf(res)).toEqual(["newPassword"]);
      expect(changePassword).not.toHaveBeenCalled();
    },
  );

  it("stays on the step with a field error in the form (Eval admin UI: Identity errors show as field errors)", async () => {
    const user = userEvent.setup();
    render(await ChangePasswordPage());
    await user.type(screen.getByLabelText(/Mật khẩu hiện tại/), "one-time-pw");
    await user.type(screen.getByLabelText(/^Mật khẩu mới/), "abc");
    await user.type(screen.getByLabelText(/Xác nhận mật khẩu mới/), "abc");
    await user.click(screen.getByRole("button", { name: /Đổi mật khẩu/ }));
    expect(await screen.findByRole("alert")).toBeTruthy();
    expect(screen.getByLabelText(/^Mật khẩu mới/)).toBeTruthy();
    expect(redirect).not.toHaveBeenCalled();
  });

  it("redirects /label back to the change-password step (Eval admin UI: The labelling screen is unreachable before the change)", async () => {
    await expect(LabelPage()).rejects.toThrow("NEXT_REDIRECT");
    expect(redirect).toHaveBeenCalledWith("/change-password");
    expect(nextTask).not.toHaveBeenCalled();
  });

  it("redirects admin pages back to the change-password step (Eval admin UI: The labelling screen is unreachable before the change)", async () => {
    await expect(AdminLayout({ children: null })).rejects.toThrow(
      "NEXT_REDIRECT",
    );
    expect(redirect).toHaveBeenCalledWith("/change-password");
    expect(nextTask).not.toHaveBeenCalled();
  });

  it("accepts a password of minimum length (Eval admin UI: A password of the minimum length is accepted)", async () => {
    await expect(
      changePasswordAction(
        input({ newPassword: "abcd", confirmPassword: "abcd" }),
      ),
    ).rejects.toThrow("NEXT_REDIRECT");
    expect(changePassword).toHaveBeenCalledTimes(1);
    expect(changePassword).toHaveBeenCalledWith({
      userId: "u-l",
      oldPassword: "one-time-pw",
      newPassword: "abcd",
    });
    expect(redirect).toHaveBeenCalledWith("/label");
  });

  it("never changes another user's password (Eval admin UI: A restricted session cannot change another user's password)", async () => {
    const other = await changePasswordAction({
      ...input(),
      userId: "u-someone-else",
    } as never);
    expect(other.ok).toBe(false);
    expect(other.ok === false && other.error).toBe(
      "Bạn không có quyền thực hiện thao tác này.",
    );
    expect(changePassword).not.toHaveBeenCalled();

    changePassword.mockRejectedValueOnce(
      new ConnectError("denied", Code.PermissionDenied),
    );
    const denied = await changePasswordAction(input());
    expect(denied.ok).toBe(false);
    expect(denied.ok === false && denied.error).toBe(
      "Bạn không có quyền thực hiện thao tác này.",
    );
    expect(fieldsOf(denied)).toEqual([]);

    const jar = await cookies();
    expect(jar.set).not.toHaveBeenCalled();
    expect(redirect).not.toHaveBeenCalled();
    expect(refreshSession).not.toHaveBeenCalled();
  });

  it("redirects an anonymous caller to login (Eval admin UI: A restricted session cannot change another user's password)", async () => {
    vi.mocked(getPrincipal).mockReturnValue(null);
    await expect(changePasswordAction(input())).rejects.toThrow(
      "NEXT_REDIRECT",
    );
    expect(changePassword).not.toHaveBeenCalled();
  });

  it("sends a labeler with a permanent password to the labelling screen (Labeling UI: Login sends a labeler to the labelling screen)", async () => {
    login.mockResolvedValue({
      result: {
        token: jwt({ sub: "u-l", scopes: ["eval.label"], exp: future() }),
        refreshToken: "R1",
        mustChangePassword: false,
      },
    });
    const fd = new FormData();
    fd.set("identifier", "lan@example.com");
    fd.set("password", "permanent-pw");
    await expect(loginAction({ ok: false }, fd)).rejects.toThrow(
      "NEXT_REDIRECT",
    );
    expect(redirect).toHaveBeenCalledWith("/label");
  });

  it("lets a labeler through the guards once the flag is false (Labeling UI: Login sends a labeler to the labelling screen)", async () => {
    vi.mocked(getPrincipal).mockReturnValue(labeler);
    vi.mocked(nextTask).mockResolvedValue({ status: "unavailable" });
    render(await LabelPage());
    expect(redirect).not.toHaveBeenCalled();
    expect(nextTask).toHaveBeenCalledTimes(1);
  });
});
