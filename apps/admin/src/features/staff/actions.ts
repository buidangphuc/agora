"use server";

import { NO_PERMISSION } from "@fe-platform/contract/views/access";
import { revalidatePath } from "next/cache";

import { requirePermission } from "@/lib/gateway/permission";
import {
  type StaffFailure,
  type StaffPasswordResult,
  type StaffWriteResult,
  archiveStaffGroup,
  createStaff,
  createStaffGroup,
  endStaff,
  listStaffGroups,
  resetStaffPassword,
  restoreStaff,
  setOwner,
  setStaffGroups,
  updateStaffGroup,
} from "@/lib/gateway/staff";
import { validateIdentifier } from "@fe-platform/session/credentials";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

export type StaffActionResult<T = null> =
  | { ok: true; data: T }
  | { ok: false; error: string; fieldErrors?: Record<string, string> };

const STAFF_PATH = "/admin/staff";
const GROUPS_PATH = "/admin/staff/groups";
const DENIED = NO_PERMISSION;
const INVALID = "Dữ liệu không hợp lệ";
const UNAVAILABLE = "Chưa lưu được. Vui lòng thử lại.";

const fieldFail = (field: string, message: string) => ({
  ok: false as const,
  error: INVALID,
  fieldErrors: { [field]: message },
});

function groupError(name: string, description: string, permissions: string[]) {
  if (!name || [...name].length > 60) {
    return fieldFail("name", "Tên nhóm dài từ 1 đến 60 ký tự.");
  }
  if ([...description.trim()].length > 300) {
    return fieldFail("description", "Mô tả dài tối đa 300 ký tự.");
  }
  if (permissions.length === 0) {
    return fieldFail("permissions", "Chọn ít nhất một quyền.");
  }
  return null;
}

function refused(path: string): { ok: false; error: string } | null {
  const { principal, allowed } = requirePermission("staff.manage");
  if (!principal) return redirectGuestToLogin(path);
  return allowed ? null : { ok: false, error: DENIED };
}

const NO_MEMBER = "Không tìm thấy tài khoản nhân viên.";
const NO_GROUP = "Không tìm thấy nhóm quyền.";
const STALE_GROUP =
  "Nhóm vừa được người khác sửa. Hãy tải lại trang rồi thử lại.";
const WRONG_STATE = "Tài khoản đang ở trạng thái không cho phép thao tác này.";
const KEEPS_OWNER =
  "Không thể thôi làm chủ sàn: sàn phải luôn còn ít nhất một chủ sàn đang hoạt động, và tài khoản có mua hoặc bán hàng không chuyển được thành nhân viên.";

function failed(
  res: StaffFailure,
  path: string,
  notFound = NO_MEMBER,
  wrongState = WRONG_STATE,
): { ok: false; error: string } {
  if (res.status === "unauthenticated") return redirectGuestToLogin(path);
  if (res.words) return { ok: false, error: res.words };
  if (res.status === "forbidden") return { ok: false, error: DENIED };
  if (res.status === "invalid") return { ok: false, error: INVALID };
  if (res.status === "not_found") return { ok: false, error: notFound };
  if (res.status === "failed_precondition") {
    return { ok: false, error: wrongState };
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
    return fieldFail("identifier", res.words ?? "Tài khoản đã tồn tại");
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
  revalidatePath(STAFF_PATH, "layout");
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
  const invalid = groupError(name, input.description, input.permissions);
  if (invalid) return invalid;
  const res = await createStaffGroup({ ...input, name });
  if (res.status === "ok") {
    revalidatePath(GROUPS_PATH);
    return { ok: true, data: null };
  }
  if (res.status === "already_exists") {
    return fieldFail("name", res.words ?? "Tên nhóm đã được dùng");
  }
  return failed(res, GROUPS_PATH);
}

export async function updateGroupAction(input: {
  groupId: string;
  name: string;
  description: string;
  permissions: string[];
  basePermissions: string[];
  shownMemberCount: number;
}): Promise<StaffActionResult> {
  const path = `${GROUPS_PATH}/${encodeURIComponent(input.groupId)}`;
  const no = refused(path);
  if (no) return no;
  const name = input.name.trim();
  const invalid = groupError(name, input.description, input.permissions);
  if (invalid) return invalid;
  const current = await listStaffGroups();
  if (current.status !== "ok") return failed(current, path, NO_GROUP);
  const group = current.groups.find((g) => g.id === input.groupId);
  const base = new Set(input.basePermissions);
  const removes = input.basePermissions.some(
    (p) => !input.permissions.includes(p),
  );
  if (
    !group ||
    group.permissions.length !== base.size ||
    !group.permissions.every((p) => base.has(p)) ||
    (removes && group.memberCount !== input.shownMemberCount)
  ) {
    return { ok: false, error: STALE_GROUP };
  }
  const res = await updateStaffGroup({
    groupId: input.groupId,
    name,
    description: input.description,
    permissions: input.permissions,
  });
  if (res.status === "ok") {
    revalidatePath(GROUPS_PATH, "layout");
    return { ok: true, data: null };
  }
  if (res.status === "already_exists") {
    return fieldFail("name", res.words ?? "Tên nhóm đã được dùng");
  }
  return failed(res, path, NO_GROUP);
}

export async function archiveGroupAction(
  groupId: string,
): Promise<StaffActionResult> {
  const path = `${GROUPS_PATH}/${encodeURIComponent(groupId)}`;
  const no = refused(path);
  if (no) return no;
  const res = await archiveStaffGroup(groupId);
  if (res.status !== "ok") return failed(res, path, NO_GROUP);
  revalidatePath(GROUPS_PATH);
  return { ok: true, data: null };
}

async function changeStaff(
  userId: string,
  call: () => Promise<StaffWriteResult>,
  wrongState?: string,
): Promise<StaffActionResult> {
  const path = `${STAFF_PATH}/${encodeURIComponent(userId)}`;
  const no = refused(path);
  if (no) return no;
  const res = await call();
  if (res.status !== "ok") return failed(res, path, NO_MEMBER, wrongState);
  revalidatePath(STAFF_PATH, "layout");
  return { ok: true, data: null };
}

async function newPassword(
  userId: string,
  call: () => Promise<StaffPasswordResult>,
): Promise<StaffActionResult<{ oneTimePassword: string }>> {
  const path = `${STAFF_PATH}/${encodeURIComponent(userId)}`;
  const no = refused(path);
  if (no) return no;
  const res = await call();
  if (res.status !== "ok") return failed(res, path);
  revalidatePath(STAFF_PATH, "layout");
  return { ok: true, data: { oneTimePassword: res.oneTimePassword } };
}

export async function endStaffAction(userId: string) {
  return changeStaff(userId, () => endStaff(userId));
}

export async function setOwnerAction(input: {
  userId: string;
  owner: boolean;
}) {
  return changeStaff(
    input.userId,
    () => setOwner(input),
    input.owner ? WRONG_STATE : KEEPS_OWNER,
  );
}

export async function restoreStaffAction(userId: string) {
  return newPassword(userId, () => restoreStaff(userId));
}

export async function resetStaffPasswordAction(userId: string) {
  return newPassword(userId, () => resetStaffPassword(userId));
}
