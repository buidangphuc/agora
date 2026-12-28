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
  permission("shop.view", "Xem cửa hàng", "shop"),
  permission(
    "shop.suspend",
    "Tạm dừng cửa hàng",
    "shop",
    "shop.view",
    false,
    true,
  ),
  permission(
    "staff.manage",
    "Quản lý nhân viên và nhóm quyền",
    "system",
    "",
    true,
  ),
];

export const AREA_LABELS: Record<string, string> = {
  promotion: "Khuyến mãi",
  shop: "Cửa hàng",
  system: "Hệ thống",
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
