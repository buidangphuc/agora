import { formatVnMinutes } from "@/domain/dateTime";
import type { StaffGroupView, StaffMemberView } from "@/lib/gateway/staff";
import { Card } from "@fe-platform/ui/adapters/Card";
import { Descriptions } from "@fe-platform/ui/adapters/Descriptions";
import { Link } from "@fe-platform/ui/adapters/Link";

import { StaffControls } from "./StaffControls";
import { statusLabel } from "./domain/statusLabel";

export function StaffDetailView({
  member,
  groups,
  selfId,
}: {
  member: StaffMemberView;
  groups: StaffGroupView[];
  selfId: string;
}) {
  return (
    <div className="flex flex-col gap-6">
      <Card padded>
        <Descriptions
          items={[
            { key: "login", label: "Đăng nhập", children: member.loginHint },
            {
              key: "role",
              label: "Vai trò",
              children: member.isOwner ? "Chủ sàn" : "Nhân viên",
            },
            {
              key: "groups",
              label: "Nhóm",
              children:
                member.groups.map((g) => g.name).join(", ") || "Chưa có nhóm",
            },
            {
              key: "status",
              label: "Trạng thái",
              children: statusLabel(member),
            },
            {
              key: "lastLogin",
              label: "Đăng nhập gần nhất",
              children: member.lastLoginAt
                ? formatVnMinutes(member.lastLoginAt)
                : "Chưa đăng nhập",
            },
          ]}
        />
      </Card>
      <StaffControls member={member} groups={groups} selfId={selfId} />
      <div>
        <Link
          href={`/admin/audit?target_type=user&target_id=${encodeURIComponent(member.userId)}`}
        >
          Lịch sử thay đổi của người này
        </Link>
      </div>
    </div>
  );
}
