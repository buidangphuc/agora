"use server";

import {
  Code,
  ConnectError,
  type Interceptor,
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
import {
  AuthService,
  PrivacyService,
} from "@fe-platform/contract/platform/identity/v1/identity_connect";
import { ConsentPurpose } from "@fe-platform/contract/platform/identity/v1/identity_pb";
import { ShopService } from "@fe-platform/contract/platform/shop/v1/shop_connect";
import { authInterceptor } from "@fe-platform/gateway-server";
import { gatewayConfig } from "@fe-platform/gateway-server";
import { loginPath } from "@fe-platform/session/return-url";

import { validateShopName } from "./domain/shopName";
import { type ShopOpening, placeErrors } from "./domain/shopProfile";

const ONBOARDING_PATH = "/seller/new";
const GENERIC_ERROR = "failed";
const SHOP_PATH = "/seller/shop?open=failed";
const SHOP_TIMEOUT_MS = 5000;

export type AcceptSellerTermsResult = { ok?: true; error: string };

function bearer(token: string): Interceptor {
  return (next) => async (req) => {
    req.header.set("authorization", `Bearer ${token}`);
    return next(req);
  };
}

export async function acceptSellerTerms(
  termsVersion: string,
  shop: ShopOpening,
): Promise<AcceptSellerTermsResult> {
  const token = getToken();
  const sellerId = getPrincipal()?.id;
  if (!token || !sellerId) return { error: GENERIC_ERROR };
  const invalid =
    validateShopName(shop.name) ?? Object.values(placeErrors(shop))[0];
  if (invalid) return { error: invalid };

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

  let opened = true;
  try {
    await createPromiseClient(ShopService, transport).createShop(
      {
        name: shop.name.trim(),
        province: shop.province,
        wardCode: shop.wardCode,
      },
      { timeoutMs: SHOP_TIMEOUT_MS },
    );
  } catch {
    opened = false;
  }

  const jar = await cookies();
  const h = await headers();
  jar.set(
    sessionCookieNames(h).access,
    newToken,
    accessCookieOptions(isSecureRequest(h)),
  );
  redirect(opened ? ONBOARDING_PATH : SHOP_PATH);
  return { ok: true, error: "" };
}
