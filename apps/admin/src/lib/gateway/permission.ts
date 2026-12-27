import { type SessionPrincipal, getPrincipal } from "./session";

export function requirePermission(scope: string): {
  principal: SessionPrincipal | null;
  allowed: boolean;
} {
  const principal = getPrincipal();
  return { principal, allowed: principal?.scopes.includes(scope) ?? false };
}
