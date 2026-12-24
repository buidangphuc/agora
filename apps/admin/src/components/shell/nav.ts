export interface AdminNavItem {
  href: string;
  label: string;
  ready: boolean;
}

export const ADMIN_SCOPE = "admin";

export const ADMIN_HOME = "/admin/cockpit";

export const ADMIN_NAV: readonly AdminNavItem[] = [
  { href: "/admin/cockpit", label: "Tổng quan", ready: true },
  { href: "/admin/listings", label: "Kiểm duyệt tin đăng", ready: true },
  { href: "/admin/cases", label: "Hộp thư vụ việc", ready: true },
  { href: "/admin/reviews", label: "Đánh giá", ready: true },
  { href: "/admin/payouts", label: "Yêu cầu rút tiền", ready: true },
  { href: "/admin/users", label: "Người dùng", ready: true },
  { href: "/admin/audit", label: "Nhật ký kiểm toán", ready: true },
  { href: "/admin/vouchers", label: "Voucher sàn", ready: true },
  { href: "/admin/campaigns", label: "Chiến dịch", ready: true },
  { href: "/admin/plans", label: "Gói đăng ký", ready: true },
];

export const LABEL_HOME = "/label";

export const LABEL_NAV_ITEM: AdminNavItem = {
  href: LABEL_HOME,
  label: "Gán nhãn",
  ready: true,
};

export function visibleNav(scopes?: readonly string[]): AdminNavItem[] {
  const admin = ADMIN_NAV.filter((item) => item.ready);
  if (scopes === undefined) return admin;
  const isAdmin = scopes.includes(ADMIN_SCOPE);
  const labels = scopes.includes("eval.label");
  const items: AdminNavItem[] = isAdmin ? [...admin] : [];
  if (isAdmin || labels) items.push(LABEL_NAV_ITEM);
  return items;
}
