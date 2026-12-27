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
): StaffPermission => ({
  name,
  label,
  area,
  view,
  ownerOnly,
  sensitive: false,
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
  permission(
    "staff.manage",
    "Quản lý nhân viên và nhóm quyền",
    "system",
    "",
    true,
  ),
];
