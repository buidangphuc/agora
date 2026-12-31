import { Code, ConnectError } from "@connectrpc/connect";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { FakeJar, notFound, redirect, token } from "@/test/next";

const jar = new FakeJar();
const { login, changePassword, refreshSession, revokeOwnSession } = vi.hoisted(
  () => ({
    login: vi.fn(),
    changePassword: vi.fn(async () => ({})),
    refreshSession: vi.fn(),
    revokeOwnSession: vi.fn(),
  }),
);

vi.mock("next/headers", () => ({
  cookies: async () => jar,
  headers: async () => jar.headers(),
}));
vi.mock("next/navigation", () => ({ redirect, notFound }));
vi.mock("@/lib/clients", () => ({
  makeClients: () => ({ auth: { login, changePassword } }),
}));
vi.mock("@fe-platform/gateway-server", () => ({
  clientContextFrom: () => ({}),
  refreshSession,
  revokeOwnSession,
  sessionIdOf: () => "sid-1",
}));

import LoginPage from "@/app/login/page";

import { loginAction, logoutAction } from "./actions";
import { changePasswordAction } from "./changePasswordActions";

function form(returnUrl = "/"): FormData {
  const data = new FormData();
  data.set("identifier", "ship@example.com");
  data.set("password", "secret-pass");
  data.set("returnUrl", returnUrl);
  return data;
}

function answer(scopes: string[], mustChangePassword = false) {
  login.mockResolvedValue({
    result: {
      token: token(scopes),
      refreshToken: "refresh-1",
      mustChangePassword,
    },
  });
}

beforeEach(() => {
  jar.reset();
  vi.clearAllMocks();
});

describe("sign-in", () => {
  it("keeps its own cookies and opens the overview", async () => {
    answer(["shipment.view"]);
    await expect(loginAction({ ok: false }, form())).rejects.toThrow(
      "NEXT_REDIRECT:/overview",
    );
    expect([...jar.store.keys()]).toEqual([
      "shipping_session",
      "shipping_refresh",
    ]);
  });

  it("remembers a forced password change in its own cookie", async () => {
    answer([], true);
    await expect(loginAction({ ok: false }, form())).rejects.toThrow(
      "NEXT_REDIRECT:/change-password",
    );
    expect(jar.store.get("shipping_session.mcp")).toBe("1");
  });

  it("turns away an account without shipment.view", async () => {
    answer(["order.view"]);
    await expect(loginAction({ ok: false }, form())).rejects.toThrow(
      "NEXT_REDIRECT:/forbidden",
    );
  });

  it("returns to the page that asked for the sign-in", async () => {
    answer(["shipment.view"]);
    await expect(
      loginAction({ ok: false }, form("/incidents")),
    ).rejects.toThrow("NEXT_REDIRECT:/incidents");
  });
});

describe("sign-out", () => {
  it("revokes the session and clears the three cookies", async () => {
    jar.set("shipping_session", token(["shipment.view"]));
    jar.set("shipping_refresh", "refresh-1");
    jar.set("shipping_session.mcp", "1");
    await expect(logoutAction()).rejects.toThrow("NEXT_REDIRECT:/login");
    expect(revokeOwnSession).toHaveBeenCalledOnce();
    expect([...jar.store.keys()]).toEqual([]);
  });
});

describe("forced password change", () => {
  it("works with no scope, clears the flag and opens the overview", async () => {
    jar.set("shipping_session", token([]));
    jar.set("shipping_refresh", "refresh-1");
    jar.set("shipping_session.mcp", "1");
    refreshSession.mockResolvedValue({
      token: token(["shipment.view"]),
      refreshToken: "refresh-2",
    });
    await expect(
      changePasswordAction({
        oldPassword: "one-time",
        newPassword: "new-secret-pass",
        confirmPassword: "new-secret-pass",
      }),
    ).rejects.toThrow("NEXT_REDIRECT:/overview");
    expect(changePassword).toHaveBeenCalledOnce();
    expect(jar.store.has("shipping_session.mcp")).toBe(false);
  });
});

describe("forced password change that ends at the sign-in", () => {
  const input = {
    oldPassword: "one-time",
    newPassword: "new-secret-pass",
    confirmPassword: "new-secret-pass",
  };

  beforeEach(() => {
    jar.set("shipping_session", token([]));
    jar.set("shipping_refresh", "refresh-1");
    jar.set("shipping_session.mcp", "1");
  });

  it.each([
    [
      "the refresh fails",
      () => refreshSession.mockRejectedValueOnce(new Error("timeout")),
    ],
    [
      "the refresh gives no token",
      () => refreshSession.mockResolvedValueOnce({ token: "" }),
    ],
    ["there is no refresh cookie", () => jar.delete("shipping_refresh")],
    [
      "the session is refused",
      () =>
        changePassword.mockRejectedValueOnce(
          new ConnectError("revoked", Code.Unauthenticated),
        ),
    ],
  ])("shows the form when %s", async (_name, arrange) => {
    arrange();
    await expect(changePasswordAction(input)).rejects.toThrow(
      "NEXT_REDIRECT:/login",
    );
    expect([...jar.store.keys()]).toEqual([]);
    await expect(
      LoginPage({ searchParams: Promise.resolve({}) }),
    ).resolves.toBeTruthy();
  });
});
