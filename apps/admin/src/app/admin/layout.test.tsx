import { render, screen, within } from "@testing-library/react";
import type { ReactElement } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";

const getPrincipal = vi.hoisted(() => vi.fn());
const redirectGuest = vi.hoisted(() => vi.fn());
vi.mock("@/lib/gateway/session", () => ({ getPrincipal }));
vi.mock("@fe-platform/session/guest-guard", () => ({
  redirectGuestToLoginFromHeader: redirectGuest,
}));
vi.mock("@/features/auth/actions", () => ({ logoutAction: vi.fn() }));
vi.mock("next/navigation", () => ({
  redirect: vi.fn(),
  usePathname: () => "/admin/cockpit",
}));
vi.mock("next/headers", () => ({
  cookies: async () => ({ get: () => undefined }),
}));

import AdminLayout from "./layout";

beforeEach(() => {
  getPrincipal.mockReset();
  redirectGuest.mockReset();
});

describe("admin layout gate", () => {
  it("sends a guest to the admin login", async () => {
    getPrincipal.mockReturnValue(null);
    await AdminLayout({ children: "secret" });
    expect(redirectGuest).toHaveBeenCalled();
  });

  it("tells a signed-in user without any permission", async () => {
    getPrincipal.mockReturnValue({
      id: "u1",
      name: "b",
      scopes: ["listing.read"],
    });
    render((await AdminLayout({ children: "secret" })) as ReactElement);
    expect(
      screen.getByRole("heading", { name: "Tài khoản chưa được giao quyền" }),
    ).toBeVisible();
    expect(screen.queryByText("secret")).toBeNull();
    expect(redirectGuest).not.toHaveBeenCalled();
  });

  it("shows Không có quyền to a signed-in user without the admin scope", async () => {
    getPrincipal.mockReturnValue({
      id: "u1",
      name: "l",
      scopes: ["eval.label"],
    });
    render((await AdminLayout({ children: "secret" })) as ReactElement);
    expect(
      screen.getByRole("heading", { name: /Không có quyền/ }),
    ).toBeVisible();
    expect(screen.queryByText("secret")).toBeNull();
    expect(redirectGuest).not.toHaveBeenCalled();
  });

  it("renders the shell and the page for an admin", async () => {
    getPrincipal.mockReturnValue({
      id: "u1",
      name: "root",
      scopes: ["insight.view"],
    });
    render((await AdminLayout({ children: "secret" })) as ReactElement);
    expect(redirectGuest).not.toHaveBeenCalled();
    expect(screen.getByText("secret")).toBeVisible();
    expect(screen.getByRole("navigation", { name: "Quản trị" })).toBeVisible();
  });

  it("links the labelling screen for an admin (Labeling UI: An admin can label too)", async () => {
    getPrincipal.mockReturnValue({
      id: "u1",
      name: "root",
      scopes: ["insight.view", "eval.label"],
    });
    render((await AdminLayout({ children: "secret" })) as ReactElement);
    const nav = screen.getByRole("navigation", { name: "Quản trị" });
    expect(
      within(nav)
        .getAllByRole("link")
        .map((a) => a.getAttribute("href")),
    ).toContain("/label");
  });
});

describe("admin layout labeler refusal", () => {
  it.each(["/admin/listings", "/admin/users", "/admin/eval/batches"])(
    "refuses a labeler on every admin route (Labeling UI: A labeler opening an admin page is refused) %s",
    async (path) => {
      getPrincipal.mockReturnValue({
        id: "l1",
        name: "lab",
        scopes: ["eval.label"],
      });
      render((await AdminLayout({ children: `page ${path}` })) as ReactElement);
      expect(
        screen.getByRole("heading", { name: "Không có quyền" }),
      ).toBeVisible();
      expect(screen.queryByText(`page ${path}`)).toBeNull();
      expect(redirectGuest).not.toHaveBeenCalled();
    },
  );
});
