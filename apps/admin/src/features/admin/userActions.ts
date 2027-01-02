"use server";

import { wordsFor } from "@/lib/gateway/words";
import { NO_PERMISSION } from "@fe-platform/contract/views/access";
import { revalidatePath } from "next/cache";

import { parseVnDateTimeLocal } from "@/domain/dateTime";
import { CALLER_STATUS_REASONS } from "@/features/admin/domain/codeLabels";
import { requirePermission } from "@/lib/gateway/permission";
import { type UserStatusName, setUserStatus } from "@/lib/gateway/users";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

export type UserStatusActionResult =
  | { ok: true; message: string }
  | { ok: false; error: string };

const PATH = "/admin/users";
const STATUSES: UserStatusName[] = [
  "active",
  "restricted",
  "suspended",
  "banned",
];
const MAX_NOTE = 500;

const fail = (error: string): UserStatusActionResult => ({ ok: false, error });

function field(fd: FormData, key: string): string {
  const v = fd.get(key);
  return typeof v === "string" ? v : "";
}

export async function setUserStatusAction(
  formData: FormData,
): Promise<UserStatusActionResult> {
  const { principal, allowed } = requirePermission("user.set_status");
  if (!principal) redirectGuestToLogin(PATH);
  if (!allowed) {
    return fail(NO_PERMISSION);
  }

  const userId = field(formData, "userId");
  const status = field(formData, "status") as UserStatusName;
  const reasonField = field(formData, "reason");
  const note = field(formData, "note");
  if (!userId || !STATUSES.includes(status)) {
    return fail("Dữ liệu không hợp lệ; trạng thái không thay đổi.");
  }
  if (!reasonField) return fail("Vui lòng chọn mã lý do.");
  const reason = CALLER_STATUS_REASONS.find((r) => String(r) === reasonField);
  if (reason === undefined) {
    return fail("Dữ liệu không hợp lệ; trạng thái không thay đổi.");
  }
  if (note.length > MAX_NOTE) return fail("Ghi chú tối đa 500 ký tự.");

  let until: Date | undefined;
  if (status === "suspended") {
    const d = parseVnDateTimeLocal(field(formData, "until"));
    if (!d || d.getTime() <= Date.now()) {
      return fail("Chọn thời điểm kết thúc tạm khóa trong tương lai.");
    }
    until = d;
  }

  const res = await setUserStatus({
    userId,
    status,
    reason,
    note,
    until,
  });
  if ("words" in res && res.words) return fail(res.words);
  switch (res.status) {
    case "ok":
      revalidatePath(PATH);
      return {
        ok: true,
        message: `Đã cập nhật trạng thái; đã đăng xuất ${res.sessionsRevoked} phiên.`,
      };
    case "unauthenticated":
      return redirectGuestToLogin(PATH);
    case "forbidden":
      return fail(NO_PERMISSION);
    case "invalid":
      return fail("Dữ liệu không hợp lệ; trạng thái không thay đổi.");
    case "not_found":
      return fail("Không tìm thấy người dùng này; trạng thái không thay đổi.");
    case "erased":
      return fail(wordsFor("identity.platform/USER_ERASED"));
    case "failed_precondition":
      return fail(
        "Không thể thay đổi trạng thái của chính bạn hoặc của một quản trị viên khác.",
      );
    default:
      return fail(
        "Hệ thống chưa ghi nhận được thao tác; trạng thái không thay đổi. Vui lòng thử lại sau.",
      );
  }
}
