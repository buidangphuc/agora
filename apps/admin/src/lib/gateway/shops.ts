import { type Answer, answer } from "@/lib/gateway/words";
import "server-only";

import { Code, ConnectError } from "@connectrpc/connect";

import {
  ShopStatus,
  ShopSuspensionReason,
} from "@fe-platform/contract/platform/shop/v1/shop_pb";
import { labelOf } from "@fe-platform/contract/views/labels";

import { makeClients } from "./client.js";
import { getToken } from "./session.js";

const TIMEOUT_MS = 5000;
const PAGE_SIZE = 20;

export type ShopStatusName = "active" | "closed" | "suspended";

export interface ShopRow {
  shopId: string;
  ownerId: string;
  name: string;
  slug: string;
  province: number;
  status: ShopStatusName | "";
  suspendReason: string;
}

export interface ShopFilters {
  query: string;
  ownerId: string;
  status: ShopStatusName | "";
  cursor: string;
}

export type ListShopsResult =
  | { status: "ok"; rows: ShopRow[]; nextCursor: string }
  | { status: "unauthenticated" | "forbidden" | "unavailable" };

export type SetShopSuspensionStatus =
  | "ok"
  | "refused"
  | "not_found"
  | "unauthenticated"
  | "forbidden"
  | "unavailable"
  | "unknown";

const ENUMS: Record<ShopStatusName, ShopStatus> = {
  active: ShopStatus.ACTIVE,
  closed: ShopStatus.CLOSED,
  suspended: ShopStatus.SUSPENDED,
};

const NAMES: Record<ShopStatus, ShopRow["status"]> = {
  [ShopStatus.UNSPECIFIED]: "",
  [ShopStatus.ACTIVE]: "active",
  [ShopStatus.CLOSED]: "closed",
  [ShopStatus.SUSPENDED]: "suspended",
};

function failure(err: unknown): Exclude<SetShopSuspensionStatus, "ok"> {
  if (!(err instanceof ConnectError)) return "unknown";
  switch (err.code) {
    case Code.Unauthenticated:
      return "unauthenticated";
    case Code.PermissionDenied:
      return "forbidden";
    case Code.NotFound:
      return "not_found";
    case Code.Unavailable:
      return "unavailable";
    case Code.InvalidArgument:
      return "refused";
    default:
      return "unknown";
  }
}

export async function listShops({
  query,
  ownerId,
  status,
  cursor,
}: ShopFilters): Promise<ListShopsResult> {
  try {
    const res = await makeClients(getToken()).shop.listShopsForStaff(
      {
        query,
        ownerId,
        status: status ? ENUMS[status] : ShopStatus.UNSPECIFIED,
        page: { cursor, pageSize: PAGE_SIZE },
      },
      { timeoutMs: TIMEOUT_MS },
    );
    return {
      status: "ok",
      nextCursor: res.page?.nextCursor ?? "",
      rows: res.shops.map((s) => ({
        shopId: s.shopId,
        ownerId: s.ownerId,
        name: s.name,
        slug: s.slug,
        province: s.province,
        status: NAMES[s.status] ?? "",
        suspendReason: [
          s.suspendReasonCode
            ? labelOf(
                "shopSuspensionReason",
                ShopSuspensionReason[s.suspendReasonCode],
              )
            : "",
          s.suspendReason,
        ]
          .filter(Boolean)
          .join(": "),
      })),
    };
  } catch (err) {
    const status = failure(err);
    return {
      status:
        status === "unauthenticated" || status === "forbidden"
          ? status
          : "unavailable",
    };
  }
}

export async function setShopSuspension(
  shopId: string,
  suspended: boolean,
  reasonCode: ShopSuspensionReason,
  reason: string,
): Promise<Answer<SetShopSuspensionStatus>> {
  try {
    await makeClients(getToken()).shop.setShopSuspension(
      { shopId, suspended, reasonCode, reason },
      { timeoutMs: TIMEOUT_MS },
    );
    return "ok";
  } catch (err) {
    return answer(failure(err), err);
  }
}
