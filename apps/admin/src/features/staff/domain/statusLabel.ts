import type { StaffMemberView } from "@/lib/gateway/staff";
import { labelOf } from "@fe-platform/contract/views/labels";

export const statusLabel = (m: StaffMemberView) =>
  m.employmentEnded
    ? labelOf("userStatusReason", "EMPLOYMENT_ENDED")
    : labelOf("userStatus", m.status);
