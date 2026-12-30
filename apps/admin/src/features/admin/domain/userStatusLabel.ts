import type { AccountStatusName } from "@/lib/gateway/users";

export const STATUS_LABEL: Record<AccountStatusName, string> = {
  active: "Hoạt động",
  restricted: "Hạn chế",
  suspended: "Tạm khóa",
  banned: "Cấm",
  deleted: "Đã xóa",
  unknown: "Không xác định",
};
