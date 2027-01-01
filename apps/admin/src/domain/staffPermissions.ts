export interface StaffPermission {
  name: string;
  label: string;
  area: string;
  sensitive: boolean;
  ownerOnly: boolean;
  view: string;
}

const permission = (
  name: string,
  label: string,
  area: string,
  view = "",
  ownerOnly = false,
  sensitive = false,
): StaffPermission => ({
  name,
  label,
  area,
  view,
  ownerOnly,
  sensitive,
});

export const STAFF_PERMISSIONS: readonly StaffPermission[] = [
  permission("voucher.view", "Xem voucher", "promotion"),
  permission("voucher.edit", "Tạo và sửa voucher", "promotion", "voucher.view"),
  permission("campaign.view", "Xem chiến dịch", "promotion"),
  permission(
    "campaign.edit",
    "Tạo và sửa chiến dịch",
    "promotion",
    "campaign.view",
  ),
  permission("order.view", "Xem đơn hàng", "order"),
  permission("order.edit", "Xử lý đơn hàng", "order", "order.view"),
  permission("order.force_cancel", "Buộc hủy đơn", "order", "order.view"),
  permission("return.view", "Xem trả hàng", "order"),
  permission(
    "return.decide",
    "Quyết định trả hàng",
    "order",
    "return.view",
    false,
    true,
  ),
  permission("cod_flag.view", "Xem cờ COD", "order"),
  permission("cod_flag.decide", "Xử lý cờ COD", "order", "cod_flag.view"),
  permission("shipment.view", "Xem kiện hàng", "shipping"),
  permission(
    "shipment.edit",
    "Chuyển trạng thái kiện hàng",
    "shipping",
    "shipment.view",
  ),
  permission("dispute.view", "Xem khiếu nại", "support"),
  permission(
    "dispute.decide",
    "Phán quyết khiếu nại",
    "support",
    "dispute.view",
    false,
    true,
  ),
  permission("kyc.view", "Xem hồ sơ xác minh", "kyc"),
  permission(
    "kyc.open_document",
    "Mở tài liệu xác minh",
    "kyc",
    "kyc.view",
    false,
    true,
  ),
  permission("kyc.decide", "Duyệt hồ sơ xác minh", "kyc", "kyc.view"),
  permission("moderation.view", "Xem tin chờ duyệt", "moderation"),
  permission(
    "moderation.decide",
    "Duyệt và khóa tin đăng",
    "moderation",
    "moderation.view",
  ),
  permission("report.view", "Xem báo cáo vi phạm", "moderation"),
  permission(
    "report.decide",
    "Xử lý báo cáo vi phạm",
    "moderation",
    "report.view",
  ),
  permission("review.view", "Xem đánh giá đã ẩn", "moderation"),
  permission("review.hide", "Ẩn và hiện đánh giá", "moderation", "review.view"),
  permission("user.view", "Xem người dùng", "user"),
  permission(
    "user.set_status",
    "Đổi trạng thái tài khoản",
    "user",
    "user.view",
    false,
    true,
  ),
  permission("shop.view", "Xem cửa hàng", "shop"),
  permission(
    "shop.suspend",
    "Tạm dừng cửa hàng",
    "shop",
    "shop.view",
    false,
    true,
  ),
  permission("payout.view", "Xem yêu cầu rút tiền", "finance"),
  permission(
    "payout.decide",
    "Quyết định rút tiền",
    "finance",
    "payout.view",
    false,
    true,
  ),
  permission("refund.view", "Xem hoàn tiền", "finance"),
  permission(
    "refund.decide",
    "Quyết định hoàn tiền",
    "finance",
    "refund.view",
    false,
    true,
  ),
  permission("payment.view", "Tra cứu thanh toán", "finance"),
  permission(
    "payment.refund",
    "Hoàn tiền thanh toán",
    "finance",
    "payment.view",
    false,
    true,
  ),
  permission("wallet.view", "Xem ví người bán", "finance"),
  permission(
    "wallet.adjust",
    "Điều chỉnh ví người bán",
    "finance",
    "wallet.view",
    false,
    true,
  ),
  permission("xu.view", "Xem xu của người mua", "finance"),
  permission("insight.view", "Xem số liệu và vận hành", "insight"),
  permission("audit.view", "Xem nhật ký kiểm toán", "system", "", false, true),
  permission("referral.view", "Xem thưởng giới thiệu bị giữ", "promotion"),
  permission(
    "referral.decide",
    "Duyệt hoặc hủy thưởng giới thiệu",
    "promotion",
    "referral.view",
    false,
    true,
  ),
  permission("plan.view", "Xem gói đăng ký", "plan"),
  permission("eval.admin", "Quản lý lô đánh giá AI", "ai"),
  permission("eval.label", "Gán nhãn đánh giá AI", "ai"),
  permission(
    "staff.manage",
    "Quản lý nhân viên và nhóm quyền",
    "system",
    "",
    true,
  ),
];

export const AREA_LABELS: Record<string, string> = {
  ai: "Chất lượng AI",
  insight: "Số liệu",
  plan: "Gói và quảng cáo",
  finance: "Tài chính",
  kyc: "Xác minh người bán",
  moderation: "Kiểm duyệt",
  order: "Đơn hàng",
  promotion: "Khuyến mãi",
  shipping: "Vận chuyển",
  shop: "Cửa hàng",
  support: "Chăm sóc khách hàng",
  system: "Hệ thống",
  user: "Người dùng",
};

export function togglePermission(
  selected: readonly string[],
  name: string,
  on: boolean,
  permissions: readonly StaffPermission[],
): string[] {
  const next = new Set(selected);
  if (on) {
    next.add(name);
    const view = permissions.find((p) => p.name === name)?.view;
    if (view) next.add(view);
  } else {
    next.delete(name);
    for (const p of permissions) if (p.view === name) next.delete(p.name);
  }
  return [...next].sort();
}
