"use server";

import { revalidatePath } from "next/cache";

import { requirePermission } from "@/lib/gateway/permission";
import {
  type StaffFailure,
  createStaff,
  createStaffGroup,
  setStaffGroups,
} from "@/lib/gateway/staff";
import { validateIdentifier } from "@fe-platform/session/credentials";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

export type StaffActionResult<T = null> =
  | { ok: true; data: T }
  | { ok: false; error: string; fieldErrors?: Record<string, string> };

const STAFF_PATH = "/admin/staff";
const GROUPS_PATH = "/admin/staff/groups";
const DENIED = "Không có quyền";
const INVALID = "Dữ liệu không hợp lệ";
const UNAVAILABLE = "Chưa lưu được. Vui lòng thử lại.";

const fieldFail = (field: string, message: string) => ({
  ok: false as const,
  error: INVALID,
  fieldErrors: { [field]: message },
});

function refused(path: string): { ok: false; error: string } | null {
  const { principal, allowed } = requirePermission("staff.manage");
  if (!principal) return redirectGuestToLogin(path);
  return allowed ? null : { ok: false, error: DENIED };
}

function failed(res: StaffFailure, path: string): { ok: false; error: string } {
  if (res.status === "unauthenticated") return redirectGuestToLogin(path);
  if (res.status === "forbidden") return { ok: false, error: DENIED };
  if (res.status === "invalid") return { ok: false, error: INVALID };
  if (res.status === "not_found") {
    return { ok: false, error: "Không tìm thấy tài khoản nhân viên." };
  }
  return { ok: false, error: UNAVAILABLE };
}

export async function createStaffAction(input: {
  identifier: string;
  displayName: string;
  groupIds: string[];
}): Promise<StaffActionResult<{ oneTimePassword: string }>> {
  const no = refused(STAFF_PATH);
  if (no) return no;
  if (validateIdentifier(input.identifier)) {
    return fieldFail(
      "identifier",
      "Vui lòng nhập số điện thoại hoặc email hợp lệ.",
    );
  }
  const name = input.displayName.trim();
  if (!name || [...name].length > 100) {
    return fieldFail("displayName", "Tên dài từ 1 đến 100 ký tự.");
  }
  const res = await createStaff({
    identifier: input.identifier,
    displayName: name,
    groupIds: input.groupIds,
  });
  if (res.status === "ok") {
    revalidatePath(STAFF_PATH);
    return { ok: true, data: { oneTimePassword: res.oneTimePassword } };
  }
  if (res.status === "already_exists") {
    return fieldFail("identifier", "Tài khoản đã tồn tại");
  }
  return failed(res, STAFF_PATH);
}

export async function setStaffGroupsAction(input: {
  userId: string;
  groupIds: string[];
}): Promise<StaffActionResult> {
  const no = refused(STAFF_PATH);
  if (no) return no;
  const res = await setStaffGroups(input);
  if (res.status !== "ok") return failed(res, STAFF_PATH);
  revalidatePath(STAFF_PATH);
  return { ok: true, data: null };
}

export async function createGroupAction(input: {
  name: string;
  description: string;
  permissions: string[];
}): Promise<StaffActionResult> {
  const no = refused(GROUPS_PATH);
  if (no) return no;
  const name = input.name.trim();
  if (!name || [...name].length > 60) {
    return fieldFail("name", "Tên nhóm dài từ 1 đến 60 ký tự.");
  }
  if ([...input.description.trim()].length > 300) {
    return fieldFail("description", "Mô tả dài tối đa 300 ký tự.");
  }
  if (input.permissions.length === 0) {
    return fieldFail("permissions", "Chọn ít nhất một quyền.");
  }
  const res = await createStaffGroup({ ...input, name });
  if (res.status === "ok") {
    revalidatePath(GROUPS_PATH);
    return { ok: true, data: null };
  }
  if (res.status === "already_exists") {
    return fieldFail("name", "Tên nhóm đã được dùng");
  }
  return failed(res, GROUPS_PATH);
}
