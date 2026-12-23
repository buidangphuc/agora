import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

vi.mock("@/features/auth/LoginForm", () => ({
  LoginForm: ({ returnUrl }: { returnUrl?: string }) => (
    <div data-testid="form" data-return-url={returnUrl ?? ""} />
  ),
}));

import Page from "./page";

async function renderPage(sp: Record<string, string | string[] | undefined>) {
  render(await Page({ searchParams: Promise.resolve(sp) }));
  return screen.getByTestId("form").getAttribute("data-return-url");
}

describe("login page returnUrl (frontend-login-return)", () => {
  it("passes a safe searchParams.returnUrl to the form", async () => {
    expect(await renderPage({ returnUrl: "/listing/abc" })).toBe(
      "/listing/abc",
    );
  });

  it("passes no returnUrl when absent", async () => {
    expect(await renderPage({})).toBe("");
  });

  it("does not pass an unsafe returnUrl to the form", async () => {
    const v = await renderPage({ returnUrl: "https://evil.example" });
    expect(v).not.toContain("evil");
  });
});

describe("login page next param (cross-app entry from the seller app)", () => {
  it("passes a safe next to the form", async () => {
    expect(await renderPage({ next: "/account/orders" })).toBe(
      "/account/orders",
    );
  });

  it("prefers next over returnUrl", async () => {
    expect(await renderPage({ next: "/cart", returnUrl: "/chat" })).toBe(
      "/cart",
    );
  });

  it("does not fall back to returnUrl when next is unsafe", async () => {
    expect(
      await renderPage({ next: "https://evil.example", returnUrl: "/chat" }),
    ).toBe("");
  });

  it("does not pass an unsafe next to the form", async () => {
    for (const next of ["https://evil.example", "//evil", "/\t/evil"]) {
      const { unmount } = render(
        await Page({ searchParams: Promise.resolve({ next }) }),
      );
      expect(screen.getByTestId("form").dataset.returnUrl).toBe("");
      unmount();
    }
  });
});
