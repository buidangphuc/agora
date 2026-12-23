const EXACT = new Set([
  "/login",
  "/change-password",
  "/label",
  "/forbidden",
  "/favicon.ico",
  "/robots.txt",
]);

export function labelerMayOpen(pathname: string): boolean {
  return EXACT.has(pathname) || pathname.startsWith("/_next/");
}
