import type { AccountStatusName } from "@/lib/gateway/users";
import { labelOf } from "@fe-platform/contract/views/labels";

export const userStatusText = (status: AccountStatusName) =>
  labelOf("userStatus", status);
