import type { SessionPrincipal } from "./session";

export const PROMOTION_ADMIN_SCOPES = ["admin", "promotion.admin"] as const;

export function isPromotionAdmin(principal: SessionPrincipal): boolean {
  return PROMOTION_ADMIN_SCOPES.every((s) => principal.scopes.includes(s));
}

export const EVAL_LABEL_SCOPE = "eval.label";

export function isAdmin(principal: SessionPrincipal): boolean {
  return principal.scopes.includes("admin");
}

export function canLabel(principal: SessionPrincipal): boolean {
  return isAdmin(principal) || principal.scopes.includes(EVAL_LABEL_SCOPE);
}

export function isLabelerOnly(principal: SessionPrincipal): boolean {
  return canLabel(principal) && !isAdmin(principal);
}

export function scopesOfToken(token: string): string[] | null {
  const parts = token.split(".");
  if (parts.length !== 3) return null;
  try {
    const b64 = parts[1].replace(/-/g, "+").replace(/_/g, "/");
    const payload = JSON.parse(Buffer.from(b64, "base64").toString("utf8")) as {
      scopes?: string[];
    };
    return payload.scopes ?? [];
  } catch {
    return null;
  }
}

export function mustChangePassword(principal: SessionPrincipal): boolean {
  return principal.mustChangePassword ?? principal.scopes.length === 0;
}
