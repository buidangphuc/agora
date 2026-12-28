import { readdirSync, statSync } from "node:fs";
import { join, relative } from "node:path";

import { describe, expect, it } from "vitest";

import {
  PAGES,
  guardPath,
  landingFor,
  menuFor,
  startPageFor,
} from "./areas";

const APP = join(__dirname, "../app");
const VISITOR = ["listing.read", "search:read"];
const voucher = [...VISITOR, "voucher.view", "voucher.edit"];
const campaign = [...VISITOR, "campaign.view", "campaign.edit"];
const owner = [
  "admin",
  "promotion.admin",
  "eval.label",
  "eval.admin",
  "voucher.view",
  "voucher.edit",
  "campaign.view",
  "campaign.edit",
  "staff.manage",
  "order.view",
  "order.edit",
  "order.force_cancel",
  "return.view",
  "return.decide",
  "cod_flag.view",
  "cod_flag.decide",
];

const hrefs = (scopes: string[]) =>
  menuFor(scopes).flatMap((a) => a.pages.map((p) => p.path));

function pageFiles(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    const full = join(dir, name);
    if (statSync(full).isDirectory()) return pageFiles(full);
    return name === "page.tsx" ? [full] : [];
  });
}

describe("the areas of the admin app", () => {
  it("a voucher member sees one item", () => {
    expect(hrefs(voucher)).toEqual(["/admin/vouchers"]);
    expect(menuFor(voucher)[0]?.pages[0]?.label).toBe("Voucher sàn");
  });

  it("an order member sees the pages of the permissions held", () => {
    const returns = [...VISITOR, "return.view"];
    const orders = [...VISITOR, "order.view", "cod_flag.view"];
    expect(hrefs(returns)).toEqual(["/admin/returns"]);
    expect(startPageFor(returns)).toBe("/admin/returns");
    expect(hrefs(orders)).toEqual(["/admin/orders", "/admin/cod-flags"]);
    expect(startPageFor(orders)).toBe("/admin/orders");
    expect(menuFor(orders).map((a) => a.area)).toEqual(["Đơn hàng"]);
  });

  it("a shop member starts on the shops", () => {
    const shop = [...VISITOR, "shop.view"];
    expect(hrefs(shop)).toEqual(["/admin/shops"]);
    expect(startPageFor(shop)).toBe("/admin/shops");
    expect(menuFor(shop).map((a) => a.area)).toEqual(["Cửa hàng"]);
    expect(guardPath("/admin/shops", voucher)).toBe("deny");
  });

  it("the owner sees every area", () => {
    expect([...hrefs(owner)].sort()).toEqual(
      [
        "/admin/cockpit",
        "/admin/listings",
        "/admin/cases",
        "/admin/reviews",
        "/admin/orders",
        "/admin/returns",
        "/admin/cod-flags",
        "/admin/payouts",
        "/admin/users",
        "/admin/audit",
        "/admin/vouchers",
        "/admin/campaigns",
        "/admin/plans",
        "/admin/staff",
        "/admin/staff/groups",
        "/label",
      ].sort(),
    );
  });

  it("each person starts on the first page they may open", () => {
    expect(startPageFor(voucher)).toBe("/admin/vouchers");
    expect(startPageFor(campaign)).toBe("/admin/campaigns");
    expect(startPageFor(["eval.label"])).toBe("/label");
    expect(startPageFor(owner)).toBe("/admin/cockpit");
    expect(startPageFor(VISITOR)).toBeNull();
    expect(landingFor(voucher, "/")).toBe("/admin/vouchers");
    expect(landingFor(voucher, "/admin/users")).toBe("/admin/vouchers");
    expect(landingFor(voucher, "/admin/vouchers/new")).toBe(
      "/admin/vouchers/new",
    );
  });

  it("every page file is in the list", () => {
    const listed = new Set(PAGES.map((p) => p.path));
    const missing = ["admin", "label"]
      .flatMap((d) => pageFiles(join(APP, d)))
      .filter(
        (f) => !listed.has(`/${relative(APP, f).replace(/\/page\.tsx$/, "")}`),
      )
      .map((f) => relative(APP, f));
    expect(missing).toEqual([]);
  });
});
