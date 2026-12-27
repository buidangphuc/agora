"use client";

import type { StaffGroupView, StaffMemberView } from "@/lib/gateway/staff";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { useState } from "react";

import { ConfirmAction, signInAgain } from "./ConfirmAction";
import { StaffGroupsForm } from "./StaffGroupsForm";
import {
  endStaffAction,
  resetStaffPasswordAction,
  restoreStaffAction,
  setOwnerAction,
} from "./actions";

export function StaffControls({
  member,
  groups,
  selfId,
}: {
  member: StaffMemberView;
  groups: StaffGroupView[];
  selfId: string;
}) {
  const [password, setPassword] = useState("");
  const { userId, displayName, isOwner, employmentEnded } = member;
  if (member.status === "deleted") return null;
  const self = userId === selfId;
  const reveal = (data: { oneTimePassword: string }) =>
    setPassword(data.oneTimePassword);

  return (
    <div className="flex flex-col items-start gap-4">
      {employmentEnded ? (
        <ConfirmAction
          label="Khôi phục"
          description={`${displayName} được làm việc lại, chưa thuộc nhóm nào và nhận mật khẩu một lần mới.`}
          confirmLabel="Xác nhận khôi phục"
          onConfirm={() => restoreStaffAction(userId)}
          onDone={reveal}
        />
      ) : (
        <div className="flex flex-wrap items-start gap-3">
          {isOwner || self ? null : (
            <StaffGroupsForm
              userId={userId}
              memberName={displayName}
              current={member.groups}
              groups={groups}
            />
          )}
          {self ? null : (
            <ConfirmAction
              label="Cấp mật khẩu mới"
              description={signInAgain(1)}
              confirmLabel="Xác nhận cấp mật khẩu"
              onConfirm={() => resetStaffPasswordAction(userId)}
              onDone={reveal}
            />
          )}
          {isOwner || self ? null : (
            <ConfirmAction
              label="Cho nghỉ việc"
              description={signInAgain(1)}
              confirmLabel="Xác nhận cho nghỉ việc"
              danger
              onConfirm={() => endStaffAction(userId)}
              onDone={() => setPassword("")}
            />
          )}
          {isOwner ? (
            <ConfirmAction
              label="Thôi làm chủ sàn"
              description={signInAgain(1)}
              confirmLabel="Xác nhận thôi làm chủ sàn"
              danger
              onConfirm={() => setOwnerAction({ userId, owner: false })}
            />
          ) : member.status === "active" ? (
            <ConfirmAction
              label="Đặt làm chủ sàn"
              description={`${displayName} sẽ có mọi quyền của sàn, kể cả quản lý nhân viên.`}
              confirmLabel="Xác nhận đặt làm chủ sàn"
              onConfirm={() => setOwnerAction({ userId, owner: true })}
            />
          ) : null}
        </div>
      )}
      {password ? (
        <Alert
          type="success"
          title="Mật khẩu mới"
          description={
            <div className="flex flex-col gap-2">
              <span>
                Mật khẩu một lần để giao cho nhân viên, chỉ hiển thị một lần:
              </span>
              <code data-testid="one-time-password">{password}</code>
            </div>
          }
        />
      ) : null}
    </div>
  );
}
