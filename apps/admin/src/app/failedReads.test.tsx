import { readdirSync, statSync } from "node:fs";
import { join, relative, resolve } from "node:path";

import { cleanup, render, screen } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

vi.mock("next/navigation", () => ({
  redirect: vi.fn(),
  notFound: vi.fn(),
  usePathname: () => "/",
  useSearchParams: () => new URLSearchParams(),
  useRouter: () => ({ refresh: vi.fn(), push: vi.fn(), replace: vi.fn() }),
}));
vi.mock("next/cache", () => ({ revalidatePath: vi.fn() }));
vi.mock("next/headers", () => ({
  cookies: () => ({ get: () => undefined }),
  headers: () => new Headers(),
}));
vi.mock("@/lib/gateway/session", () => ({
  getToken: () => "tok",
  getPrincipal: () => ({
    id: "u-staff",
    name: "Staff",
    scopes: [
      "audit.view",
      "campaign.edit",
      "campaign.view",
      "cod_flag.view",
      "dispute.view",
      "eval.admin",
      "eval.label",
      "insight.view",
      "kyc.view",
      "moderation.view",
      "order.view",
      "payment.view",
      "payout.view",
      "plan.view",
      "referral.view",
      "report.view",
      "return.view",
      "refund.view",
      "review.view",
      "shop.view",
      "staff.manage",
      "user.view",
      "voucher.edit",
      "voucher.view",
      "wallet.adjust",
      "wallet.view",
      "xu.view",
    ],
  }),
}));

const APP = resolve(__dirname);

function walk(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    const path = join(dir, name);
    return statSync(path).isDirectory() ? walk(path) : [path];
  });
}

const pages = walk(join(APP, "admin"))
  .filter((path) => path.endsWith("/page.tsx"))
  .map((path) => relative(APP, path));

beforeEach(() => {
  vi.stubEnv("GATEWAY_URL", "http://127.0.0.1:1");
  vi.stubGlobal("fetch", () => Promise.reject(new Error("network")));
});
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.unstubAllEnvs();
});

describe("a page whose read fails", () => {
  it.each(pages)("keeps its one title: %s", async (file) => {
    const page = await import(/* @vite-ignore */ join(APP, file));
    const element: ReactElement = await page.default({
      params: Promise.resolve({
        userId: "u-1",
        orderId: "o-1",
        groupId: "g-1",
        id: "l-1",
        code: "SALE10",
      }),
      searchParams: Promise.resolve({
        id: "x-1",
        seller: "u-1",
        dispute: "d-1",
      }),
    });
    render(element);
    expect(screen.getAllByRole("heading", { level: 1 })).toHaveLength(1);
  });
});
