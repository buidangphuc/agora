/**
 * Server-only gateway module for referral (SharingService), reached — like
 * every other domain — ONLY through the gateway (ARCHITECTURE Rule 1). A
 * per-request client is built from the caller's httpOnly `session` cookie,
 * mirroring sessions.ts / promotion.ts (SharingService is not part of the shared
 * makeClients bundle, so it stays a self-contained gateway module). No business
 * logic here: referral owns short codes/UTM/OG; this module forwards and
 * maps proto → plain view types.
 */
import "server-only";

import { createPromiseClient } from "@connectrpc/connect";

import { formatNumericDate } from "@/domain/dateTime";

import { SharingService } from "@fe-platform/contract/platform/sharing/v1/sharing_connect";

import type { ShareTargetType } from "@fe-platform/contract/platform/sharing/v1/sharing_pb";
import { gatewayTransport } from "@fe-platform/gateway-server";
import { getToken } from "./session.js";

function sharing() {
  const transport = gatewayTransport({ token: getToken() });
  return createPromiseClient(SharingService, transport);
}

const PAGE_SIZE = 20;

export interface ViewMyShareLink {
  shortCode: string;
  target: ShareTargetType;
  targetId: string;
  clickCount: number;
  createdAt: string;
}

/** The caller's own links, newest first; null when they cannot be read. */
export async function listMyShareLinks(
  cursor: string,
): Promise<{ links: ViewMyShareLink[]; nextCursor: string } | null> {
  try {
    const res = await sharing().listMyShareLinks({
      page: { cursor, pageSize: PAGE_SIZE },
    });
    return {
      links: res.links.map((l) => ({
        shortCode: l.shortCode,
        target: l.targetKind,
        targetId: l.targetId,
        clickCount: Number(l.clickCount),
        createdAt: l.createdAt
          ? formatNumericDate(Number(l.createdAt.seconds) * 1000)
          : "",
      })),
      nextCursor: res.page?.nextCursor ?? "",
    };
  } catch {
    return null;
  }
}

export async function deleteShareLink(shortCode: string): Promise<void> {
  await sharing().deleteShareLink({ shortCode });
}

export interface ViewShareLink {
  target: ShareTargetType;
  targetId: string;
  utm: Record<string, string>;
  ogTitle: string;
  ogDescription: string;
  ogImageUrl: string;
  clickCount: number;
}

/** Create a short link pointing at a target. */
export async function createShareLink(
  target: ShareTargetType,
  targetId: string,
  utm?: Record<string, string>,
): Promise<string> {
  const res = await sharing().createShareLink({
    targetKind: target,
    targetId,
    utm: utm ?? {},
  });
  return res.shortCode;
}

/** Resolve a short code back to its target plus OG metadata for previews. */
export async function resolveShareLink(
  shortCode: string,
): Promise<ViewShareLink | null> {
  try {
    const res = await sharing().resolveShareLink({ shortCode });
    return {
      target: res.targetKind,
      targetId: res.targetId,
      utm: res.utm ?? {},
      ogTitle: res.ogMeta?.title ?? "",
      ogDescription: res.ogMeta?.description ?? "",
      ogImageUrl: res.ogMeta?.imageUrl ?? "",
      clickCount: Number(res.clickCount),
    };
  } catch {
    return null;
  }
}
