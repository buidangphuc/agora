// @vitest-environment node
import { Code, ConnectError } from "@connectrpc/connect";
import { NextRequest } from "next/server";
import { beforeEach, describe, expect, it, vi } from "vitest";

const refreshSession = vi.hoisted(() => vi.fn());
const jar = vi.hoisted(() => new Map<string, string>());
vi.mock("@/lib/gateway/refresh", () => ({ refreshSession }));
vi.mock("next/headers", () => ({
  cookies: () => ({
    get: (name: string) =>
      jar.has(name) ? { name, value: jar.get(name) } : undefined,
  }),
  headers: () => new Headers(),
}));

import { getPrincipal, getToken } from "@/lib/gateway/session";
import { middleware } from "./middleware";

function jwt(payload: object): string {
  const part = (o: object) =>
    Buffer.from(JSON.stringify(o)).toString("base64url");
  return `${part({ alg: "RS256" })}.${part(payload)}.sig`;
}
const nowSec = () => Math.floor(Date.now() / 1000);

const writtenBefore = (access: string, refresh: string) => [
  `session=${access}; Path=/; Expires=Thu, 24 Dec 2026 00:00:00 GMT; Max-Age=3600; HttpOnly; SameSite=lax`,
  `agora_refresh=${refresh}; Path=/; Expires=Sat, 23 Jan 2027 00:00:00 GMT; Max-Age=2592000; HttpOnly; SameSite=lax`,
];

function nextVisit(setCookies: string[], headers: Record<string, string> = {}) {
  const cookie = setCookies.map((c) => c.split(";")[0]).join("; ");
  jar.clear();
  for (const pair of cookie.split("; ")) {
    const at = pair.indexOf("=");
    jar.set(pair.slice(0, at), pair.slice(at + 1));
  }
  return new NextRequest("http://localhost/account/orders", {
    headers: { cookie, ...headers },
  });
}

const withoutExpires = (res: Response) =>
  res.headers.getSetCookie().map((c) => c.replace(/ Expires=[^;]+;/, ""));

beforeEach(() => {
  refreshSession.mockReset();
});

describe("a buyer session written before the shared session package", () => {
  it("is still accepted without a refresh", async () => {
    const access = jwt({
      sub: "u1",
      name: "Nguyễn Lan",
      scopes: ["search:read"],
      exp: nowSec() + 1800,
    });
    const res = await middleware(nextVisit(writtenBefore(access, "R1")));
    expect(refreshSession).not.toHaveBeenCalled();
    expect(res.headers.getSetCookie()).toEqual([]);
    expect(res.headers.get("x-middleware-request-cookie")).toBe(
      `session=${access}; agora_refresh=R1`,
    );
    expect(getToken()).toBe(access);
    expect(getPrincipal()).toMatchObject({ id: "u1", name: "Nguyễn Lan" });
  });

  it("is still accepted over https, where the names carry no prefix", async () => {
    const access = jwt({ exp: nowSec() + 1800 });
    const res = await middleware(
      nextVisit(writtenBefore(access, "R1"), { "x-forwarded-proto": "https" }),
    );
    expect(refreshSession).not.toHaveBeenCalled();
    expect(res.headers.getSetCookie()).toEqual([]);
  });

  it("is refreshed with its old refresh cookie and written back unchanged in form", async () => {
    const next = jwt({ exp: nowSec() + 3600 });
    refreshSession.mockResolvedValue({ token: next, refreshToken: "R2" });
    const stale = writtenBefore(jwt({ exp: nowSec() - 60 }), "R1");
    const http = await middleware(nextVisit(stale));
    expect(refreshSession).toHaveBeenCalledWith(
      "R1",
      expect.anything(),
      expect.any(String),
    );
    expect(withoutExpires(http)).toEqual([
      `session=${next}; Path=/; Max-Age=3600; HttpOnly; SameSite=lax`,
      "agora_refresh=R2; Path=/; Max-Age=2592000; HttpOnly; SameSite=lax",
    ]);
    const https = await middleware(
      nextVisit(stale, { "x-forwarded-proto": "https" }),
    );
    expect(withoutExpires(https)).toEqual([
      `session=${next}; Path=/; Max-Age=3600; Secure; HttpOnly; SameSite=lax`,
      "agora_refresh=R2; Path=/; Max-Age=2592000; Secure; HttpOnly; SameSite=lax",
    ]);
  });

  it("is cleared under the same names when the refresh is refused", async () => {
    refreshSession.mockRejectedValue(
      new ConnectError("reused", Code.Unauthenticated),
    );
    const res = await middleware(
      nextVisit(writtenBefore(jwt({ exp: nowSec() - 60 }), "R1")),
    );
    expect(res.headers.getSetCookie()).toEqual([
      "session=; Path=/; Expires=Thu, 01 Jan 1970 00:00:00 GMT",
      "agora_refresh=; Path=/; Expires=Thu, 01 Jan 1970 00:00:00 GMT",
    ]);
  });
});
