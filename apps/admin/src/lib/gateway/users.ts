/**
 * Admin user listing and enforcement over the Gateway's AccountAdminService.
 * server-only; never throws and never returns an error message (it could carry
 * upstream addresses). The gateway enforces the user permissions.
 */
import { wordsOf } from "@/lib/gateway/words";
import "server-only";

import { Timestamp } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";

import { errorReasons } from "@fe-platform/contract/errors";
import {
  UserStatus as Pb,
  UserStatusReason,
} from "@fe-platform/contract/platform/identity/v1/identity_pb";

import { makeClients } from "./client.js";
import { getToken } from "./session.js";

export type UserStatusName = "active" | "restricted" | "suspended" | "banned";
export type AccountStatusName = UserStatusName | "deleted" | "unknown";

export interface AdminUserView {
  id: string;
  displayName: string;
  /** Masked phone number or email address. */
  loginHint: string;
  roles: string[];
  status: AccountStatusName;
  statusReason: UserStatusReason;
  /** ISO-8601 UTC, "" if none. */
  statusUntil: string;
}

export type ListUsersResult =
  | { status: "ok"; users: AdminUserView[]; nextCursor: string }
  | { status: "unauthenticated" | "forbidden" | "invalid" | "unavailable" };

export type SetUserStatusResult =
  | { status: "ok"; user: AdminUserView; sessionsRevoked: number }
  | {
      status:
        | "unauthenticated"
        | "forbidden"
        | "invalid"
        | "failed_precondition"
        | "erased"
        | "not_found"
        | "unavailable";
      words?: string;
    };

const PAGE_SIZE = 20;
const LIST_TIMEOUT_MS = 5000;
const SET_TIMEOUT_MS = 10000;

const TO_PB: Record<UserStatusName, Pb> = {
  active: Pb.ACTIVE,
  restricted: Pb.RESTRICTED,
  suspended: Pb.SUSPENDED,
  banned: Pb.BANNED,
};

const FROM_PB: Record<Pb, AccountStatusName> = {
  [Pb.UNSPECIFIED]: "unknown",
  [Pb.ACTIVE]: "active",
  [Pb.RESTRICTED]: "restricted",
  [Pb.SUSPENDED]: "suspended",
  [Pb.BANNED]: "banned",
  [Pb.DELETED]: "deleted",
};

function toView(u: {
  id: string;
  displayName: string;
  loginHint: string;
  roles: string[];
  status: Pb;
  statusChangeReason?: UserStatusReason;
  statusUntil?: Timestamp;
}): AdminUserView {
  return {
    id: u.id,
    displayName: u.displayName,
    loginHint: u.loginHint,
    roles: [...u.roles],
    status: FROM_PB[u.status] ?? "unknown",
    statusReason: u.statusChangeReason ?? UserStatusReason.UNSPECIFIED,
    statusUntil: u.statusUntil?.toDate().toISOString() ?? "",
  };
}

export async function listUsers(
  filters: { query: string; status?: UserStatusName },
  cursor: string,
): Promise<ListUsersResult> {
  try {
    const { accountAdmin } = makeClients(getToken());
    const res = await accountAdmin.listUsers(
      {
        query: filters.query,
        status: filters.status ? TO_PB[filters.status] : Pb.UNSPECIFIED,
        page: { cursor, pageSize: PAGE_SIZE },
      },
      { timeoutMs: LIST_TIMEOUT_MS },
    );
    return {
      status: "ok",
      nextCursor: res.page?.nextCursor ?? "",
      users: res.users.map(toView),
    };
  } catch (err) {
    if (err instanceof ConnectError) {
      if (err.code === Code.Unauthenticated)
        return { status: "unauthenticated" };
      if (err.code === Code.PermissionDenied) return { status: "forbidden" };
      if (err.code === Code.InvalidArgument) return { status: "invalid" };
    }
    return { status: "unavailable" };
  }
}

export async function setUserStatus(input: {
  userId: string;
  status: UserStatusName;
  reason: UserStatusReason;
  note: string;
  until?: Date;
}): Promise<SetUserStatusResult> {
  try {
    const { accountAdmin } = makeClients(getToken());
    const res = await accountAdmin.setUserStatus(
      {
        userId: input.userId,
        status: TO_PB[input.status],
        reason: input.reason,
        note: input.note,
        until:
          input.status === "suspended" && input.until
            ? Timestamp.fromDate(input.until)
            : undefined,
      },
      { timeoutMs: SET_TIMEOUT_MS },
    );
    if (!res.user) return { status: "unavailable" };
    return {
      status: "ok",
      user: toView(res.user),
      sessionsRevoked: res.sessionsRevoked,
    };
  } catch (err) {
    if (err instanceof ConnectError) {
      if (err.code === Code.Unauthenticated)
        return { status: "unauthenticated" };
      if (err.code === Code.PermissionDenied)
        return { status: "forbidden", words: wordsOf(err) };
      if (err.code === Code.InvalidArgument)
        return { status: "invalid", words: wordsOf(err) };
      if (err.code === Code.FailedPrecondition)
        return {
          status: errorReasons(err, "identity.platform").includes("USER_ERASED")
            ? "erased"
            : "failed_precondition",
          words: wordsOf(err),
        };
      if (err.code === Code.NotFound) return { status: "not_found" };
    }
    return { status: "unavailable" };
  }
}
