export interface AdminPage {
  area: string;
  path: string;
  label: string;
  menu: boolean;
  scopes: readonly string[];
}

const OWNER_STAFF = ["staff.manage"];

const page = (
  area: string,
  path: string,
  label: string,
  scopes: readonly string[],
  menu = true,
): AdminPage => ({ area, path, label, scopes, menu });

export const PAGES: readonly AdminPage[] = [
  page("Số liệu", "/admin/cockpit", "Tổng quan", ["insight.view"]),
  page("Kiểm duyệt", "/admin/listings", "Kiểm duyệt tin đăng", [
    "moderation.view",
  ]),
  page(
    "Kiểm duyệt",
    "/admin/listings/[id]",
    "Tin đăng",
    ["moderation.view"],
    false,
  ),
  page("Kiểm duyệt", "/admin/reports", "Báo cáo vi phạm", ["report.view"]),
  page("Kiểm duyệt", "/admin/reviews", "Đánh giá", ["review.view"]),
  page("Chăm sóc khách hàng", "/admin/disputes", "Khiếu nại", ["dispute.view"]),
  page(
    "Chăm sóc khách hàng",
    "/admin/customers/[userId]",
    "Khách hàng",
    ["user.view", "order.view", "dispute.view"],
    false,
  ),
  page("Đơn hàng", "/admin/orders", "Đơn hàng", ["order.view"]),
  page(
    "Đơn hàng",
    "/admin/orders/[orderId]",
    "Chi tiết đơn hàng",
    ["order.view"],
    false,
  ),
  page("Hoàn và trả", "/admin/undos", "Việc cần xử lý", [
    "return.view",
    "refund.view",
    "dispute.view",
  ]),
  page("Hoàn và trả", "/admin/returns", "Yêu cầu trả hàng", ["return.view"]),
  page("Hoàn và trả", "/admin/payouts/refunds", "Hoàn tiền", ["refund.view"]),
  page("Hoàn và trả", "/admin/cod-flags", "Cờ COD", ["cod_flag.view"]),
  page("Tài chính", "/admin/payouts", "Yêu cầu rút tiền", ["payout.view"]),
  page("Tài chính", "/admin/payments", "Tra cứu thanh toán", ["payment.view"]),
  page("Tài chính", "/admin/wallets", "Ví người bán", ["wallet.view"]),
  page("Tài chính", "/admin/debts", "Nợ của người bán", ["wallet.view"]),
  page("Tài chính", "/admin/adjustments", "Điều chỉnh ví", ["wallet.adjust"]),
  page("Tài chính", "/admin/xu", "Xu của người mua", ["xu.view"]),
  page("Xác minh người bán", "/admin/kyc", "Hồ sơ xác minh", ["kyc.view"]),
  page("Người dùng", "/admin/users", "Người dùng", ["user.view"]),
  page("Cửa hàng", "/admin/shops", "Cửa hàng", ["shop.view"]),
  page("Hệ thống", "/admin/audit", "Nhật ký kiểm toán", ["audit.view"]),
  page("Khuyến mãi", "/admin/vouchers", "Voucher sàn", ["voucher.view"]),
  page(
    "Khuyến mãi",
    "/admin/vouchers/new",
    "Tạo voucher sàn",
    ["voucher.edit"],
    false,
  ),
  page(
    "Khuyến mãi",
    "/admin/vouchers/[code]",
    "Chi tiết voucher",
    ["voucher.view"],
    false,
  ),
  page("Khuyến mãi", "/admin/campaigns", "Chiến dịch", ["campaign.view"]),
  page(
    "Khuyến mãi",
    "/admin/campaigns/new",
    "Tạo flash sale",
    ["campaign.edit"],
    false,
  ),
  page("Khuyến mãi", "/admin/referrals", "Thưởng giới thiệu", [
    "referral.view",
  ]),
  page("Gói và quảng cáo", "/admin/plans", "Gói đăng ký", ["plan.view"]),
  page("Hệ thống", "/admin/staff", "Nhân viên", OWNER_STAFF),
  page("Hệ thống", "/admin/staff/groups", "Nhóm quyền", OWNER_STAFF),
  page("Hệ thống", "/admin/staff/[userId]", "Nhân viên", OWNER_STAFF, false),
  page(
    "Hệ thống",
    "/admin/staff/groups/[groupId]",
    "Nhóm quyền",
    OWNER_STAFF,
    false,
  ),
  page("Chất lượng AI", "/admin/eval/batches", "Lô đánh giá", ["eval.admin"]),
  page(
    "Chất lượng AI",
    "/admin/eval/labelers",
    "Người gán nhãn",
    OWNER_STAFF,
    false,
  ),
  page("Chất lượng AI", "/label", "Gán nhãn", ["eval.label"]),
];

const HOME = new Set(["/", "/admin"]);
const OPEN = new Set([
  "/login",
  "/change-password",
  "/forbidden",
  "/no-permission",
  "/favicon.ico",
  "/robots.txt",
]);

const opens = (p: AdminPage, scopes: readonly string[]) =>
  p.scopes.some((s) => scopes.includes(s));

function matches(pattern: string, pathname: string): boolean {
  const want = pattern.split("/");
  const got = pathname.split("/");
  return (
    want.length === got.length &&
    want.every((part, i) =>
      part.startsWith("[") ? got[i] !== "" : part === got[i],
    )
  );
}

export function pageFor(pathname: string): AdminPage | undefined {
  const path = pathname.replace(/(.)\/$/, "$1");
  return (
    PAGES.find((p) => p.path === path) ??
    PAGES.find((p) => matches(p.path, path))
  );
}

const MOVED_TABS: Record<string, { path: string; keep: readonly string[] }> = {
  disputes: { path: "/admin/disputes", keep: ["status", "cursor", "dispute"] },
  kyc: { path: "/admin/kyc", keep: ["status", "cursor"] },
  queue: { path: "/admin/listings", keep: ["cursor"] },
  reports: { path: "/admin/reports", keep: ["status", "cursor"] },
  cod: { path: "/admin/cod-flags", keep: [] },
};

const REFERRALS = { path: "/admin/referrals", keep: ["status", "cursor"] };

export function movedPage(
  pathname: string,
  params: URLSearchParams,
): string | null {
  if (pathname !== "/admin/cases") return null;
  const tab = params.get("tab") || (params.get("dispute") ? "disputes" : "");
  const moved = Object.hasOwn(MOVED_TABS, tab) ? MOVED_TABS[tab] : REFERRALS;
  const kept = new URLSearchParams();
  for (const key of moved.keep) {
    const value = params.get(key);
    if (value) kept.set(key, value);
  }
  const query = kept.toString();
  return query ? `${moved.path}?${query}` : moved.path;
}

export function menuFor(
  scopes: readonly string[],
): { area: string; pages: AdminPage[] }[] {
  const areas = new Map<string, AdminPage[]>();
  for (const p of PAGES) {
    if (!p.menu || !opens(p, scopes)) continue;
    areas.set(p.area, [...(areas.get(p.area) ?? []), p]);
  }
  return [...areas].map(([area, pages]) => ({ area, pages }));
}

export function startPageFor(scopes: readonly string[]): string | null {
  return PAGES.find((p) => p.menu && opens(p, scopes))?.path ?? null;
}

export function landingFor(
  scopes: readonly string[],
  returnUrl: string,
): string {
  const path = returnUrl.split(/[?#]/)[0] ?? "";
  const target = pageFor(path);
  if (!HOME.has(path) && (!target || opens(target, scopes))) return returnUrl;
  return startPageFor(scopes) ?? returnUrl;
}

export type Access = "allow" | "home" | "deny" | "unassigned";

export function guardPath(pathname: string, scopes: readonly string[]): Access {
  if (OPEN.has(pathname) || pathname.startsWith("/_next/")) return "allow";
  if (startPageFor(scopes) === null) return "unassigned";
  if (HOME.has(pathname)) return "home";
  if (pathname.startsWith("/api/admin/")) {
    return scopes.includes("insight.view") ? "allow" : "deny";
  }
  const target = pageFor(pathname);
  return target && opens(target, scopes) ? "allow" : "deny";
}
