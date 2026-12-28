import type { StaffMemberView } from "@/lib/gateway/staff";

const STATUS_LABELS: Record<StaffMemberView["status"], string> = {
  active: "Hoạt động",
  restricted: "Hạn chế",
  suspended: "Tạm khóa",
  banned: "Cấm",
  deleted: "Đã xóa",
  unknown: "Không rõ",
};

export const statusLabel = (m: StaffMemberView) =>
  m.employmentEnded ? "Đã nghỉ việc" : STATUS_LABELS[m.status];
