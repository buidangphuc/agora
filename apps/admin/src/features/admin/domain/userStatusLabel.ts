import type { UserStatusName } from "@/lib/gateway/users";
import type { AccountStatusName } from "@/lib/gateway/users";
import { labelOf } from "@fe-platform/contract/views/labels";

export const userStatusText = (status: AccountStatusName) =>
  labelOf("userStatus", status);

export const STATUS_ORDER: UserStatusName[] = [
  "active",
  "restricted",
  "suspended",
  "banned",
];
