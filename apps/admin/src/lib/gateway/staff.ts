import { wordsOf } from "@/lib/gateway/words";
import "server-only";

import { Code, ConnectError } from "@connectrpc/connect";

import {
  type StaffMember,
  UserStatus,
} from "@fe-platform/contract/platform/identity/v1/identity_pb";

import { makeClients } from "./client.js";
import { getToken } from "./session.js";
import type { AccountStatusName } from "./users.js";

export interface StaffGroupRefView {
  id: string;
  name: string;
}

export interface StaffMemberView {
  userId: string;
  displayName: string;
  loginHint: string;
  status: AccountStatusName;
  groups: StaffGroupRefView[];
  lastLoginAt: string;
  isOwner: boolean;
  employmentEnded: boolean;
}

export interface StaffGroupView {
  id: string;
  name: string;
  description: string;
  permissions: string[];
  memberCount: number;
}

export type StaffFailure = {
  status:
    | "unauthenticated"
    | "forbidden"
    | "invalid"
    | "not_found"
    | "already_exists"
    | "failed_precondition"
    | "unavailable";
  words?: string;
};

export type ListStaffResult =
  | { status: "ok"; members: StaffMemberView[]; nextCursor: string }
  | StaffFailure;
export type ListStaffGroupsResult =
  | { status: "ok"; groups: StaffGroupView[] }
  | StaffFailure;
export type CreateStaffResult =
  | { status: "ok"; oneTimePassword: string }
  | StaffFailure;
export type GetStaffResult =
  | { status: "ok"; member: StaffMemberView }
  | StaffFailure;
export type StaffPasswordResult =
  | { status: "ok"; oneTimePassword: string }
  | StaffFailure;
export type StaffWriteResult = { status: "ok" } | StaffFailure;

const PAGE_SIZE = 20;
const TIMEOUT_MS = 5000;

const STATUS: Record<UserStatus, AccountStatusName> = {
  [UserStatus.UNSPECIFIED]: "unknown",
  [UserStatus.ACTIVE]: "active",
  [UserStatus.RESTRICTED]: "restricted",
  [UserStatus.SUSPENDED]: "suspended",
  [UserStatus.BANNED]: "banned",
  [UserStatus.DELETED]: "deleted",
};

function failureOf(err: unknown): StaffFailure {
  if (!(err instanceof ConnectError)) return { status: "unavailable" };
  switch (err.code) {
    case Code.Unauthenticated:
      return { status: "unauthenticated" };
    case Code.PermissionDenied:
      return { status: "forbidden" };
    case Code.InvalidArgument:
      return { status: "invalid" };
    case Code.NotFound:
      return { status: "not_found" };
    case Code.AlreadyExists:
      return { status: "already_exists" };
    case Code.FailedPrecondition:
      return { status: "failed_precondition" };
    default:
      return { status: "unavailable" };
  }
}

function failure(err: unknown): StaffFailure {
  return { ...failureOf(err), words: wordsOf(err) };
}

function toMember(m: StaffMember): StaffMemberView {
  return {
    userId: m.userId,
    displayName: m.displayName,
    loginHint: m.loginHint,
    status: STATUS[m.status] ?? "unknown",
    groups: m.groups.map((g) => ({ id: g.id, name: g.name })),
    lastLoginAt: m.lastLoginAt?.toDate().toISOString() ?? "",
    isOwner: m.isOwner,
    employmentEnded: m.employmentEnded,
  };
}

export async function listStaff(cursor: string): Promise<ListStaffResult> {
  try {
    const { staff } = makeClients(getToken());
    const res = await staff.listStaff(
      { page: { cursor, pageSize: PAGE_SIZE } },
      { timeoutMs: TIMEOUT_MS },
    );
    return {
      status: "ok",
      nextCursor: res.page?.nextCursor ?? "",
      members: res.members.map(toMember),
    };
  } catch (err) {
    return failure(err);
  }
}

export async function listStaffGroups(): Promise<ListStaffGroupsResult> {
  try {
    const { staff } = makeClients(getToken());
    const res = await staff.listStaffGroups({}, { timeoutMs: TIMEOUT_MS });
    return {
      status: "ok",
      groups: res.groups.map((g) => ({
        id: g.id,
        name: g.name,
        description: g.description,
        permissions: [...g.permissions],
        memberCount: g.memberCount,
      })),
    };
  } catch (err) {
    return failure(err);
  }
}

export async function createStaff(input: {
  identifier: string;
  displayName: string;
  groupIds: string[];
}): Promise<CreateStaffResult> {
  try {
    const { staff } = makeClients(getToken());
    const res = await staff.createStaff(input, { timeoutMs: TIMEOUT_MS });
    return { status: "ok", oneTimePassword: res.oneTimePassword };
  } catch (err) {
    return failure(err);
  }
}

export async function setStaffGroups(input: {
  userId: string;
  groupIds: string[];
}): Promise<StaffWriteResult> {
  try {
    const { staff } = makeClients(getToken());
    await staff.setStaffGroups(input, { timeoutMs: TIMEOUT_MS });
    return { status: "ok" };
  } catch (err) {
    return failure(err);
  }
}

export async function createStaffGroup(input: {
  name: string;
  description: string;
  permissions: string[];
}): Promise<StaffWriteResult> {
  try {
    const { staff } = makeClients(getToken());
    await staff.createStaffGroup(input, { timeoutMs: TIMEOUT_MS });
    return { status: "ok" };
  } catch (err) {
    return failure(err);
  }
}

export async function getStaff(userId: string): Promise<GetStaffResult> {
  try {
    const { staff } = makeClients(getToken());
    const res = await staff.getStaff({ userId }, { timeoutMs: TIMEOUT_MS });
    if (!res.member) return { status: "unavailable" };
    return { status: "ok", member: toMember(res.member) };
  } catch (err) {
    return failure(err);
  }
}

async function write(
  call: (staff: ReturnType<typeof makeClients>["staff"]) => Promise<unknown>,
): Promise<StaffWriteResult> {
  try {
    await call(makeClients(getToken()).staff);
    return { status: "ok" };
  } catch (err) {
    return failure(err);
  }
}

export const updateStaffGroup = async (input: {
  groupId: string;
  name: string;
  description: string;
  permissions: string[];
}) =>
  write((staff) => staff.updateStaffGroup(input, { timeoutMs: TIMEOUT_MS }));

export const archiveStaffGroup = async (groupId: string) =>
  write((staff) =>
    staff.archiveStaffGroup({ groupId }, { timeoutMs: TIMEOUT_MS }),
  );

export const endStaff = async (userId: string) =>
  write((staff) => staff.endStaff({ userId }, { timeoutMs: TIMEOUT_MS }));

export const setOwner = async (input: { userId: string; owner: boolean }) =>
  write((staff) => staff.setOwner(input, { timeoutMs: TIMEOUT_MS }));

export async function restoreStaff(
  userId: string,
): Promise<StaffPasswordResult> {
  try {
    const { staff } = makeClients(getToken());
    const res = await staff.restoreStaff({ userId }, { timeoutMs: TIMEOUT_MS });
    return { status: "ok", oneTimePassword: res.oneTimePassword };
  } catch (err) {
    return failure(err);
  }
}

export async function resetStaffPassword(
  userId: string,
): Promise<StaffPasswordResult> {
  try {
    const { staff } = makeClients(getToken());
    const res = await staff.resetStaffPassword(
      { userId },
      { timeoutMs: TIMEOUT_MS },
    );
    return { status: "ok", oneTimePassword: res.oneTimePassword };
  } catch (err) {
    return failure(err);
  }
}
