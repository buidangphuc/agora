"use server";

import type { PartialMessage } from "@bufbuild/protobuf";
import {
  Code,
  ConnectError,
  type Interceptor,
  type Transport,
  createPromiseClient,
} from "@connectrpc/connect";
import { createConnectTransport } from "@connectrpc/connect-node";
import { cookies, headers } from "next/headers";
import { redirect } from "next/navigation";

import { getPrincipal, getToken } from "@/lib/gateway/session";
import {
  accessCookieOptions,
  isSecureRequest,
  sessionCookieNames,
} from "@/lib/gateway/session-cookie";
import { codeOf } from "@fe-platform/contract/errors";
import {
  AuthService,
  PrivacyService,
} from "@fe-platform/contract/platform/identity/v1/identity_connect";
import { ConsentPurpose } from "@fe-platform/contract/platform/identity/v1/identity_pb";
import { ListingService } from "@fe-platform/contract/platform/listing/v1/listing_connect";
import type { Storefront } from "@fe-platform/contract/platform/listing/v1/listing_pb";
import { authInterceptor } from "@fe-platform/gateway-server";
import { gatewayConfig } from "@fe-platform/gateway-server";
import { loginPath } from "@fe-platform/session/return-url";

import { validateShopName } from "./domain/shopName";
import { defaultSlug } from "./domain/shopSlug";

const ONBOARDING_PATH = "/seller/new";
const GENERIC_ERROR = "failed";
const SHOP_NAME_TIMEOUT_MS = 5000;

export type AcceptSellerTermsResult = { ok?: true; error: string };

function bearer(token: string): Interceptor {
  return (next) => async (req) => {
    req.header.set("authorization", `Bearer ${token}`);
    return next(req);
  };
}

async function saveShopName(
  transport: Transport,
  sellerId: string,
  displayName: string,
): Promise<void> {
  const listing = createPromiseClient(ListingService, transport);
  const opts = { timeoutMs: SHOP_NAME_TIMEOUT_MS };
  let current: PartialMessage<Storefront> = {};
  try {
    const res = await listing.getStorefront({ sellerId }, opts);
    current = res.storefront ?? {};
  } catch (err) {
    if (codeOf(err) !== Code.NotFound) throw err;
  }
  await listing.upsertStorefront(
    {
      storefront: {
        ...current,
        sellerId,
        slug: current.slug || defaultSlug(sellerId),
        displayName,
      },
    },
    opts,
  );
}

export async function acceptSellerTerms(
  termsVersion: string,
  shopName: string,
): Promise<AcceptSellerTermsResult> {
  const token = getToken();
  const sellerId = getPrincipal()?.id;
  if (!token || !sellerId) return { error: GENERIC_ERROR };
  const invalidName = validateShopName(shopName);
  if (invalidName) return { error: invalidName };

  let newToken = "";
  try {
    const transport = createConnectTransport({
      baseUrl: gatewayConfig.gatewayUrl,
      httpVersion: "1.1",
      interceptors: [authInterceptor({ token }), bearer(token)],
    });
    const res = await createPromiseClient(AuthService, transport).becomeSeller({
      termsVersion,
    });
    newToken = res.result?.token ?? "";
  } catch (err) {
    if (err instanceof ConnectError) {
      if (err.code === Code.PermissionDenied) return { error: "denied" };
      if (err.code === Code.Unauthenticated) {
        redirect(loginPath(ONBOARDING_PATH));
        return { error: GENERIC_ERROR };
      }
    }
    return { error: GENERIC_ERROR };
  }
  if (!newToken) return { error: GENERIC_ERROR };

  const transport = createConnectTransport({
    baseUrl: gatewayConfig.gatewayUrl,
    httpVersion: "1.1",
    interceptors: [authInterceptor({ token: newToken }), bearer(newToken)],
  });
  try {
    await createPromiseClient(PrivacyService, transport).recordConsent({
      records: [
        {
          purpose: ConsentPurpose.SELLER_TERMS,
          granted: true,
          version: termsVersion,
          source: "seller_onboarding",
        },
      ],
    });
  } catch {}

  try {
    await saveShopName(transport, sellerId, shopName.trim());
  } catch {}

  const jar = await cookies();
  const h = await headers();
  jar.set(
    sessionCookieNames(h).access,
    newToken,
    accessCookieOptions(isSecureRequest(h)),
  );
  redirect(ONBOARDING_PATH);
  return { ok: true, error: "" };
}
