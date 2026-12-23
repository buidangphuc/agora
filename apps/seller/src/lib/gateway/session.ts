import "server-only";

import { readSessionToken } from "@fe-platform/gateway-server";
import {
  type HeaderReader,
  decodePrincipal,
  hasScopes,
} from "@fe-platform/session";
import { type UnsafeUnwrappedHeaders, headers } from "next/headers";

import { sellerSession } from "../session-config";
import { sessionCookieNames } from "./session-cookie";

const NO_HEADERS: HeaderReader = { get: () => null };

function requestHeaders(): HeaderReader {
  try {
    const h = headers() as unknown as UnsafeUnwrappedHeaders;
    return typeof h?.get === "function" ? h : NO_HEADERS;
  } catch {
    return NO_HEADERS;
  }
}

export function getToken(): string | undefined {
  return readSessionToken(sessionCookieNames(requestHeaders()).access);
}

export interface SessionPrincipal {
  id: string;
  name: string;
  scopes: string[];
  status?: "restricted";
}

export function getPrincipal(): SessionPrincipal | null {
  const token = getToken();
  if (!token) return null;
  const p = decodePrincipal(token);
  if (!p) return null;
  return {
    id: p.id,
    name: p.name,
    scopes: p.scopes,
    ...(p.status ? { status: p.status } : {}),
  };
}

export function hasScope(scope: string): boolean {
  return getPrincipal()?.scopes.includes(scope) ?? false;
}

export function hasSellerAccess(principal: SessionPrincipal | null): boolean {
  return hasScopes(principal, sellerSession.requiredScopes);
}
