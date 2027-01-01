// @vitest-environment node
import { NextRequest } from "next/server";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it, vi } from "vitest";

vi.mock("@/lib/gateway/refresh", () => ({ refreshSession: vi.fn() }));
vi.mock("@/features/auth/actions", () => ({ logoutAction: vi.fn() }));

import NoPermissionPage from "./app/no-permission/page";
import { middleware } from "./middleware";

const VISITOR = ["listing.read", "search:read"];
const voucher = [...VISITOR, "voucher.view", "voucher.edit"];

function reqAt(path: string, scopes: string[]) {
  const body = Buffer.from(
    JSON.stringify({ sub: "s1", scopes, exp: Date.now() / 1000 + 900 }),
  ).toString("base64url");
  return new NextRequest(`http://localhost${path}`, {
    headers: { cookie: `admin_session=e30.${body}.sig` },
  });
}

async function outcome(path: string, scopes: string[]) {
  const res = await middleware(reqAt(path, scopes));
  const to = res.headers.get("location");
  if (to) return new URL(to).pathname;
  return res.status === 200 ? "pass" : String(res.status);
}

describe("admin middleware and the areas", () => {
  it("a foreign area is refused", async () => {
    expect(await outcome("/admin/users", voucher)).toBe("/forbidden");
    expect(await outcome("/admin/campaigns", voucher)).toBe("/forbidden");
    expect(await outcome("/api/admin/metrics", voucher)).toBe("403");
    expect(await outcome("/admin/vouchers", ["eval.label"])).toBe("/forbidden");
    expect(await outcome("/admin/vouchers", voucher)).toBe("pass");
    expect(await outcome("/admin/vouchers/SALE11", voucher)).toBe("pass");
    expect(await outcome("/", voucher)).toBe("/admin/vouchers");
    expect(await outcome("/admin", voucher)).toBe("/admin/vouchers");
  });

  it("an unlisted path is refused", async () => {
    expect(await outcome("/admin/nothing", ["insight.view"])).toBe(
      "/forbidden",
    );
    expect(await outcome("/label/nothing", ["insight.view"])).toBe(
      "/forbidden",
    );
  });

  it("refuses an order page without order.view", async () => {
    const returns = [...VISITOR, "return.view"];
    expect(await outcome("/admin/orders/o-1", returns)).toBe("/forbidden");
    expect(await outcome("/admin/orders", returns)).toBe("/forbidden");
    expect(await outcome("/admin/returns", returns)).toBe("pass");
    expect(await outcome("/admin/orders/o-1", ["order.view"])).toBe("pass");
  });

  it("opens the work page with return.view or refund.view", async () => {
    for (const permission of ["return.view", "refund.view"]) {
      const member = [...VISITOR, permission];
      expect(await outcome("/admin/undos", member)).toBe("pass");
      expect(await outcome("/", member)).toBe("/admin/undos");
    }
    expect(await outcome("/admin/undos", [...VISITOR, "order.view"])).toBe(
      "/forbidden",
    );
  });

  it("opens the work page with dispute.view", async () => {
    const member = [...VISITOR, "dispute.view"];
    expect(await outcome("/admin/undos", member)).toBe("pass");
    expect(await outcome("/", member)).toBe("/admin/disputes");
    expect(await outcome("/admin/returns", member)).toBe("/forbidden");
  });

  it("leads the old document tab to its page", async () => {
    const verifier = [...VISITOR, "kyc.view"];
    const moved = async (path: string) => {
      const res = await middleware(reqAt(path, verifier));
      const to = new URL(res.headers.get("location") ?? "http://none");
      return `${to.pathname}${to.search}`;
    };
    expect(await moved("/admin/cases?tab=kyc&status=REJECTED")).toBe(
      "/admin/kyc?status=REJECTED",
    );
    expect(await moved("/admin/cases?tab=kyc&cursor=c7&dispute=d1")).toBe(
      "/admin/kyc?cursor=c7",
    );
    expect(await moved("/admin/cases?tab=kyc")).toBe("/admin/kyc");
    expect(await outcome("/admin/reports", verifier)).toBe("/forbidden");
    expect(await outcome("/admin/kyc", verifier)).toBe("pass");
  });

  it("leads the old moderation tabs to their pages", async () => {
    const moved = async (path: string, permission: string) => {
      const scopes = [...VISITOR, permission];
      const res = await middleware(reqAt(path, scopes));
      const to = new URL(res.headers.get("location") ?? "http://none");
      expect(await outcome(to.pathname, scopes)).toBe("pass");
      return `${to.pathname}${to.search}`;
    };
    expect(
      await moved("/admin/cases?tab=queue&cursor=c1", "moderation.view"),
    ).toBe("/admin/listings?cursor=c1");
    expect(
      await moved(
        "/admin/cases?tab=reports&status=ACTIONED&cursor=c2",
        "report.view",
      ),
    ).toBe("/admin/reports?status=ACTIONED&cursor=c2");
    expect(
      await moved("/admin/cases?tab=queue&status=OPEN", "moderation.view"),
    ).toBe("/admin/listings");
    expect(await moved("/admin/cases?tab=reports", "report.view")).toBe(
      "/admin/reports",
    );
  });

  it("leads the old dispute tab to its page", async () => {
    const scopes = [...VISITOR, "dispute.view"];
    const moved = async (path: string) => {
      const res = await middleware(reqAt(path, scopes));
      const to = new URL(res.headers.get("location") ?? "http://none");
      expect(await outcome(to.pathname, scopes)).toBe("pass");
      return `${to.pathname}${to.search}`;
    };
    expect(
      await moved("/admin/cases?tab=disputes&status=resolved&cursor=c3"),
    ).toBe("/admin/disputes?status=resolved&cursor=c3");
    expect(await moved("/admin/cases?tab=disputes&dispute=d1&x=1")).toBe(
      "/admin/disputes?dispute=d1",
    );
    expect(await moved("/admin/cases?dispute=d1")).toBe(
      "/admin/disputes?dispute=d1",
    );
  });

  it("leads an old cases link to the held rewards", async () => {
    const follow = async (path: string, permission: string) => {
      const scopes = [...VISITOR, permission];
      const res = await middleware(reqAt(path, scopes));
      const to = new URL(res.headers.get("location") ?? "http://none");
      return [`${to.pathname}${to.search}`, await outcome(to.pathname, scopes)];
    };
    expect(await follow("/admin/cases", "referral.view")).toEqual([
      "/admin/referrals",
      "pass",
    ]);
    expect(
      await follow("/admin/cases?status=VOID&cursor=c1", "referral.view"),
    ).toEqual(["/admin/referrals?status=VOID&cursor=c1", "pass"]);
    expect(await follow("/admin/cases?tab=cod", "cod_flag.view")).toEqual([
      "/admin/cod-flags",
      "pass",
    ]);
    expect(await follow("/admin/cases", "insight.view")).toEqual([
      "/admin/referrals",
      "/forbidden",
    ]);
  });

  it("a member without a group is told so", async () => {
    expect(await outcome("/", VISITOR)).toBe("/no-permission");
    expect(await outcome("/admin/vouchers", VISITOR)).toBe("/no-permission");
    expect(await outcome("/no-permission", VISITOR)).toBe("pass");
    expect(await outcome("/api/admin/metrics", VISITOR)).toBe("403");
    const html = renderToStaticMarkup(createElement(NoPermissionPage));
    expect(html).toContain("Tài khoản chưa được giao quyền");
    expect(html).toContain("Đăng xuất");
    expect(html).not.toContain("<a ");
  });

  it("keeps the corrections for wallet.adjust", async () => {
    const reader = [...VISITOR, "wallet.view"];
    expect(await outcome("/admin/debts", reader)).toBe("pass");
    expect(await outcome("/admin/adjustments", reader)).toBe("/forbidden");
    expect(
      await outcome("/admin/adjustments", [...reader, "wallet.adjust"]),
    ).toBe("pass");
  });
});
