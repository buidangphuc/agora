// @vitest-environment node
import { NextRequest } from "next/server";
import { expect, it, vi } from "vitest";

const refreshSession = vi.hoisted(() => vi.fn());
vi.mock("@/lib/gateway/refresh", () => ({ refreshSession }));

import { LEGAL_SLUGS } from "@/features/legal/content";
import { middleware } from "./middleware";

it("has seven legal pages", () => {
  expect(LEGAL_SLUGS).toHaveLength(7);
});

it.each(LEGAL_SLUGS)(
  "anonymous legal page /%s passes through",
  async (slug) => {
    const res = await middleware(new NextRequest(`http://localhost/${slug}`));
    expect(res.status).toBe(200);
    expect(res.headers.get("x-middleware-next")).toBe("1");
    expect(res.headers.get("location")).toBeNull();
    expect(res.headers.get("x-middleware-rewrite")).toBeNull();
    expect(refreshSession).not.toHaveBeenCalled();
  },
);
