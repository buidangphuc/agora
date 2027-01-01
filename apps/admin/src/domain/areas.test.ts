import { readdirSync, statSync } from "node:fs";
import { join, relative } from "node:path";

import { describe, expect, it } from "vitest";

import {
  PAGES,
  guardPath,
  landingFor,
  menuFor,
  movedPage,
  startPageFor,
} from "./areas";
import { STAFF_PERMISSIONS } from "./staffPermissions";

const APP = join(__dirname, "../app");
const VISITOR = ["listing.read", "search:read"];
const voucher = [...VISITOR, "voucher.view", "voucher.edit"];
const campaign = [...VISITOR, "campaign.view", "campaign.edit"];
const owner = [
  "insight.view",
  "audit.view",
  "referral.view",
  "referral.decide",
  "plan.view",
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
  "kyc.view",
  "kyc.open_document",
  "kyc.decide",
  "user.view",
  "user.set_status",
  "payout.view",
  "payout.decide",
  "refund.view",
  "refund.decide",
  "payment.view",
  "payment.refund",
  "wallet.view",
  "wallet.adjust",
  "xu.view",
  "moderation.view",
  "moderation.decide",
  "report.view",
  "report.decide",
  "review.view",
  "review.hide",
  "dispute.view",
  "dispute.decide",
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
    expect(hrefs(returns)).toEqual(["/admin/undos", "/admin/returns"]);
    expect(startPageFor(returns)).toBe("/admin/undos");
    expect(menuFor(returns).map((a) => a.area)).toEqual(["Hoàn và trả"]);
    expect(menuFor(returns)[0]?.pages.map((p) => p.label)).toEqual([
      "Việc cần xử lý",
      "Yêu cầu trả hàng",
    ]);
    expect(hrefs(orders)).toEqual(["/admin/orders", "/admin/cod-flags"]);
    expect(startPageFor(orders)).toBe("/admin/orders");
    expect(menuFor(orders).map((a) => a.area)).toEqual([
      "Đơn hàng",
      "Hoàn và trả",
    ]);
  });

  it("a shop member starts on the shops", () => {
    const shop = [...VISITOR, "shop.view"];
    expect(hrefs(shop)).toEqual(["/admin/shops"]);
    expect(startPageFor(shop)).toBe("/admin/shops");
    expect(menuFor(shop).map((a) => a.area)).toEqual(["Cửa hàng"]);
    expect(guardPath("/admin/shops", voucher)).toBe("deny");
  });

  it("a verification member and a user member see their own page", () => {
    const verifier = [...VISITOR, "kyc.view"];
    const reader = [...VISITOR, "user.view"];
    expect(hrefs(verifier)).toEqual(["/admin/kyc"]);
    expect(startPageFor(verifier)).toBe("/admin/kyc");
    expect(menuFor(verifier)[0]?.area).toBe("Xác minh người bán");
    expect(menuFor(verifier)[0]?.pages[0]?.label).toBe("Hồ sơ xác minh");
    expect(hrefs(reader)).toEqual(["/admin/users"]);
    expect(startPageFor(reader)).toBe("/admin/users");
    expect(guardPath("/admin/users", verifier)).toBe("deny");
    expect(guardPath("/admin/kyc", reader)).toBe("deny");
    expect(guardPath("/admin/kyc", ["admin"])).toBe("unassigned");
    expect(guardPath("/admin/users", ["admin"])).toBe("unassigned");
  });

  it("each finance member sees the pages of one permission", () => {
    const pages: [string, [string, string][]][] = [
      ["payout.view", [["/admin/payouts", "Yêu cầu rút tiền"]]],
      ["refund.view", [["/admin/payouts/refunds", "Hoàn tiền"]]],
      ["payment.view", [["/admin/payments", "Tra cứu thanh toán"]]],
      [
        "wallet.view",
        [
          ["/admin/wallets", "Ví người bán"],
          ["/admin/debts", "Nợ của người bán"],
        ],
      ],
      ["xu.view", [["/admin/xu", "Xu của người mua"]]],
    ];
    for (const [permission, own] of pages) {
      const member = [...VISITOR, permission];
      const refunds = permission === "refund.view";
      const paths = own.map(([path]) => path);
      expect(hrefs(member)).toEqual(
        refunds ? ["/admin/undos", ...paths] : paths,
      );
      expect(startPageFor(member)).toBe(refunds ? "/admin/undos" : paths[0]);
      expect(menuFor(member)[0]?.area).toBe(
        refunds ? "Hoàn và trả" : "Tài chính",
      );
      expect(
        menuFor(member)[0]
          ?.pages.slice(-own.length)
          .map((p) => p.label),
      ).toEqual(own.map(([, label]) => label));
      for (const path of paths) expect(guardPath(path, member)).toBe("allow");
      for (const [, others] of pages) {
        for (const [other] of others) {
          if (!paths.includes(other)) {
            expect(guardPath(other, member)).toBe("deny");
          }
        }
      }
      expect(guardPath("/admin/adjustments", member)).toBe("deny");
    }
  });

  it("a member with wallet.adjust sees the corrections", () => {
    const member = [...VISITOR, "wallet.view", "wallet.adjust"];
    expect(hrefs(member)).toEqual([
      "/admin/wallets",
      "/admin/debts",
      "/admin/adjustments",
    ]);
    expect(menuFor(member)[0]?.pages.at(-1)?.label).toBe("Điều chỉnh ví");
    expect(startPageFor(member)).toBe("/admin/wallets");
    expect(guardPath("/admin/adjustments", member)).toBe("allow");
  });

  it("each moderation member sees one page", () => {
    const pages = [
      ["moderation.view", "/admin/listings", "Kiểm duyệt tin đăng"],
      ["report.view", "/admin/reports", "Báo cáo vi phạm"],
      ["review.view", "/admin/reviews", "Đánh giá"],
    ] as const;
    for (const [permission, path, label] of pages) {
      const member = [...VISITOR, permission];
      expect(hrefs(member)).toEqual([path]);
      expect(startPageFor(member)).toBe(path);
      expect(menuFor(member)[0]?.area).toBe("Kiểm duyệt");
      expect(menuFor(member)[0]?.pages[0]?.label).toBe(label);
      expect(guardPath(path, member)).toBe("allow");
      expect(guardPath("/admin/referrals", member)).toBe("deny");
      for (const [, other] of pages) {
        if (other !== path) expect(guardPath(other, member)).toBe("deny");
      }
    }
    expect(menuFor(["admin"])).toEqual([]);
    for (const [, path] of pages)
      expect(guardPath(path, ["admin"])).toBe("unassigned");
  });

  it("the owner sees every area", () => {
    expect([...hrefs(owner)].sort()).toEqual(
      [
        "/admin/cockpit",
        "/admin/listings",
        "/admin/reports",
        "/admin/reviews",
        "/admin/disputes",
        "/admin/referrals",
        "/admin/eval/batches",
        "/admin/orders",
        "/admin/undos",
        "/admin/returns",
        "/admin/cod-flags",
        "/admin/payouts",
        "/admin/payouts/refunds",
        "/admin/payments",
        "/admin/wallets",
        "/admin/debts",
        "/admin/adjustments",
        "/admin/xu",
        "/admin/kyc",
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

  it("a customer care member gets the dispute page and the work page", () => {
    const member = [...VISITOR, "dispute.view"];
    expect(hrefs(member)).toEqual(["/admin/disputes", "/admin/undos"]);
    expect(guardPath("/admin/undos", member)).toBe("allow");
    expect(guardPath("/admin/returns", member)).toBe("deny");
    expect(menuFor(member)[0]?.area).toBe("Chăm sóc khách hàng");
    expect(menuFor(member)[0]?.pages[0]?.label).toBe("Khiếu nại");
    expect(startPageFor(member)).toBe("/admin/disputes");
    expect(guardPath("/admin/disputes", member)).toBe("allow");
    expect(guardPath("/admin/referrals", member)).toBe("deny");
    expect(guardPath("/admin/disputes", ["admin"])).toBe("unassigned");
  });

  it("opens a customer page with any of three permissions", () => {
    const path = "/admin/customers/u-1";
    for (const permission of ["user.view", "order.view", "dispute.view"]) {
      const member = [...VISITOR, permission];
      expect(guardPath(path, member)).toBe("allow");
      expect(hrefs(member)).not.toContain("/admin/customers/[userId]");
    }
    expect(guardPath(path, voucher)).toBe("deny");
    expect(guardPath(path, ["admin"])).toBe("unassigned");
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

  it("opens the AI quality pages by permission", () => {
    const member = [...VISITOR, "eval.admin", "eval.label"];
    expect(startPageFor(member)).toBe("/admin/eval/batches");
    expect(hrefs(member)).toEqual(["/admin/eval/batches", "/label"]);
    expect(guardPath("/admin/eval/batches", member)).toBe("allow");
    expect(guardPath("/label", member)).toBe("allow");
    expect(guardPath("/admin/eval/labelers", member)).toBe("deny");
    expect(
      guardPath("/admin/eval/labelers", [...VISITOR, "staff.manage"]),
    ).toBe("allow");
    expect(startPageFor([...VISITOR, "eval.admin"])).toBe(
      "/admin/eval/batches",
    );
  });

  it("opens the moved pages by their own permission", () => {
    const pages = [
      ["insight.view", "/admin/cockpit"],
      ["audit.view", "/admin/audit"],
      ["plan.view", "/admin/plans"],
      ["referral.view", "/admin/referrals"],
    ] as const;
    for (const [permission, path] of pages) {
      const member = [...VISITOR, permission];
      expect(hrefs(member)).toEqual([path]);
      expect(startPageFor(member)).toBe(path);
      expect(guardPath(path, ["admin"])).toBe("unassigned");
    }
    expect(menuFor(["referral.view"])[0]?.area).toBe("Khuyến mãi");
    expect(guardPath("/api/admin/metrics", ["insight.view"])).toBe("allow");
    expect(guardPath("/api/admin/metrics", ["audit.view"])).toBe("deny");
  });

  it("leaves nobody unassigned who may open a page", () => {
    for (const { name, view } of STAFF_PERMISSIONS) {
      const scopes = view ? [name, view] : [name];
      if (PAGES.some((p) => p.scopes.some((s) => scopes.includes(s))))
        expect(startPageFor(scopes), name).not.toBeNull();
    }
    for (const p of PAGES) expect(p.scopes, p.path).not.toContain("admin");
  });

  it("leads every old cases link to its page", () => {
    const moved = (query: string) =>
      movedPage("/admin/cases", new URLSearchParams(query));
    expect(moved("")).toBe("/admin/referrals");
    expect(moved("status=RELEASED&cursor=c1")).toBe(
      "/admin/referrals?status=RELEASED&cursor=c1",
    );
    expect(moved("tab=referral&status=VOID&x=1")).toBe(
      "/admin/referrals?status=VOID",
    );
    expect(moved("tab=cod")).toBe("/admin/cod-flags");
    expect(moved("tab=reports")).toBe("/admin/reports");
    expect(moved("tab=nope")).toBe("/admin/referrals");
    expect(movedPage("/admin/referrals", new URLSearchParams())).toBeNull();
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
