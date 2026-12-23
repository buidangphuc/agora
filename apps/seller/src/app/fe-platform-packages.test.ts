import { ApiError, toApiError } from "@fe-platform/contract";
import { SESSION_PRESETS, cookieNames } from "@fe-platform/session";
import { components, primitives } from "@fe-platform/tokens";
import { Button, Card } from "@fe-platform/ui";
import { describe, expect, it } from "vitest";

describe("@fe-platform workspace packages", () => {
  it("resolve tokens from the workspace", () => {
    expect(components.button.base).toContain("min-h-touch");
    expect(primitives.touchTarget).toBe(44);
  });

  it("resolve ui components from the workspace", () => {
    expect(typeof Button).toBe("function");
    expect(typeof Card).toBe("function");
  });

  it("resolve the contract from the workspace", () => {
    expect(toApiError(new Error("x"))).toBeInstanceOf(ApiError);
  });

  it("resolve the session package from the workspace", () => {
    expect(cookieNames(SESSION_PRESETS.buyer, true).access).toBe("session");
    expect(cookieNames(SESSION_PRESETS.admin, true).access).toBe(
      "__Host-admin_session",
    );
  });
});
