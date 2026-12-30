// @vitest-environment node
import { Code, ConnectError } from "@connectrpc/connect";
import { NextRequest } from "next/server";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const refreshSession = vi.hoisted(() => vi.fn());
vi.mock("@/lib/gateway/refresh", () => ({ refreshSession }));

import { config, middleware } from "./middleware";

function jwt(exp: number, sub = "u1"): string {
  const b = (o: object) =>
    btoa(JSON.stringify(o))
      .replace(/=+$/, "")
      .replace(/\+/g, "-")
      .replace(/\//g, "_");
  return `${b({ alg: "RS256" })}.${b({ sub, exp })}.sig`;
}
const nowSec = () => Math.floor(Date.now() / 1000);

function req(cookie: string, headers: Record<string, string> = {}) {
  return new NextRequest("http://localhost/admin/users?q=1", {
    headers: cookie ? { ...headers, cookie } : headers,
  });
}

beforeEach(() => {
  refreshSession.mockReset();
});

describe("admin middleware", () => {
  it("runs on the node runtime and skips robots.txt", () => {
    expect(config.runtime).toBe("nodejs");
    expect(config.matcher[0]).toContain("robots.txt");
  });

  it("forwards the path for the login return url", async () => {
    const res = await middleware(req(""));
    expect(res.headers.get("x-middleware-request-x-pathname")).toBe(
      "/admin/users?q=1",
    );
  });

  it("refreshes an expired admin session into strict admin cookies", async () => {
    const access = jwt(nowSec() + 1800, "u2");
    refreshSession.mockResolvedValue({ token: access, refreshToken: "R2" });
    const res = await middleware(
      req(`admin_session=${jwt(nowSec() - 60)}; admin_refresh=R1`),
    );
    expect(refreshSession).toHaveBeenCalledWith(
      "R1",
      expect.anything(),
      expect.any(String),
    );
    expect(res.cookies.get("admin_session")).toEqual(
      expect.objectContaining({
        value: access,
        httpOnly: true,
        sameSite: "strict",
        maxAge: 1800,
      }),
    );
    expect(res.cookies.get("admin_refresh")).toEqual(
      expect.objectContaining({
        value: "R2",
        sameSite: "strict",
        maxAge: 28800,
      }),
    );
  });

  it("ignores the buyer session cookies", async () => {
    const res = await middleware(
      req(`session=${jwt(nowSec() - 60)}; agora_refresh=R1`),
    );
    expect(refreshSession).not.toHaveBeenCalled();
    expect(res.cookies.get("session")).toBeUndefined();
    expect(res.cookies.get("admin_session")).toBeUndefined();
  });

  it("uses __Host- names behind HTTPS", async () => {
    refreshSession.mockResolvedValue({
      token: jwt(nowSec() + 1800),
      refreshToken: "R2",
    });
    const res = await middleware(
      req("__Host-admin_refresh=R1", { "x-forwarded-proto": "https" }),
    );
    expect(refreshSession).toHaveBeenCalledWith(
      "R1",
      expect.anything(),
      expect.any(String),
    );
    expect(res.cookies.get("__Host-admin_session")?.secure).toBe(true);
  });

  it("clears both cookies when the gateway rejects the refresh token", async () => {
    refreshSession.mockRejectedValue(
      new ConnectError("revoked", Code.Unauthenticated),
    );
    const res = await middleware(
      req(`admin_session=${jwt(nowSec() - 60)}; admin_refresh=R1`),
    );
    expect(res.cookies.get("admin_session")?.value).toBe("");
    expect(res.cookies.get("admin_refresh")?.value).toBe("");
  });
});

function scopedJwt(scopes: string[]): string {
  const b = (o: object) =>
    btoa(JSON.stringify(o))
      .replace(/=+$/, "")
      .replace(/\+/g, "-")
      .replace(/\//g, "_");
  return `${b({ alg: "RS256" })}.${b({ sub: "l1", name: "lab", scopes, exp: nowSec() + 1800 })}.sig`;
}

function reqAt(path: string, scopes: string[] | null, method = "GET") {
  const cookie = scopes ? `admin_session=${scopedJwt(scopes)}` : "";
  return new NextRequest(`http://localhost${path}`, {
    method,
    headers: cookie ? { cookie } : {},
  });
}

function passesThrough(res: Response): boolean {
  return res.status === 200 && res.headers.get("x-middleware-next") === "1";
}

function sentToForbidden(res: Response): boolean {
  const loc = res.headers.get("location");
  const rewrite = res.headers.get("x-middleware-rewrite");
  const target = loc ?? rewrite;
  if (!target) return false;
  return new URL(target, "http://localhost").pathname === "/forbidden";
}

describe("labeler enforcement in middleware", () => {
  it.each(["/admin/listings", "/admin/users", "/admin/eval/batches"])(
    "does not let a labeler session through to %s (Labeling UI: A labeler opening an admin page is refused)",
    async (path) => {
      const res = await middleware(reqAt(path, ["eval.label"]));
      expect(passesThrough(res)).toBe(false);
      expect(sentToForbidden(res)).toBe(true);
    },
  );

  it.each(["/", "/admin"])(
    "sends a labeler from %s to the labelling screen",
    async (path) => {
      const res = await middleware(reqAt(path, ["eval.label"]));
      expect(res.headers.get("location")).toBe("http://localhost/label");
    },
  );

  it.each([["GET"], ["POST"]])(
    "answers 403 to a labeler on /api/admin/metrics via %s (Labeling UI: A labeler calling an admin API route is denied)",
    async (method) => {
      const res = await middleware(
        reqAt("/api/admin/metrics", ["eval.label"], method),
      );
      expect(res.status).toBe(403);
      expect(passesThrough(res)).toBe(false);
    },
  );

  it.each([
    "/login",
    "/change-password",
    "/label",
    "/forbidden",
    "/_next/static/x.js",
  ])(
    "lets a labeler session through to %s (Labeling UI: Exempt routes stay reachable for a labeler)",
    async (path) => {
      const res = await middleware(reqAt(path, ["eval.label"]));
      expect(passesThrough(res)).toBe(true);
    },
  );

  it("lets a labeler POST to the exempt /label route that hosts the logout action (Labeling UI: Exempt routes stay reachable for a labeler)", async () => {
    const res = await middleware(reqAt("/label", ["eval.label"], "POST"));
    expect(passesThrough(res)).toBe(true);
  });

  it("lets an admin session through to admin pages and admin api (Labeling UI: A labeler opening an admin page is refused)", async () => {
    for (const path of ["/admin/users", "/api/admin/metrics"]) {
      const res = await middleware(reqAt(path, ["insight.view", "user.view"]));
      expect(passesThrough(res)).toBe(true);
    }
  });

  it("treats a session holding both staff permissions and eval.label as staff (Labeling UI: A labeler opening an admin page is refused)", async () => {
    const res = await middleware(
      reqAt("/admin/users", ["insight.view", "eval.label", "user.view"]),
    );
    expect(passesThrough(res)).toBe(true);
  });

  it("leaves an anonymous visitor to the layout login redirect (Labeling UI: An anonymous visitor is redirected to login)", async () => {
    const res = await middleware(reqAt("/admin/users", null));
    expect(passesThrough(res)).toBe(true);
    expect(sentToForbidden(res)).toBe(false);
  });
});

function rawCookieReq(path: string, token: string) {
  return new NextRequest(`http://localhost${path}`, {
    headers: { cookie: `admin_session=${token}` },
  });
}

function b64u(o: object): string {
  return Buffer.from(JSON.stringify(o)).toString("base64url");
}

describe("labeler enforcement edge cases", () => {
  it("answers a JSON 403 to a labeler on other /api/admin routes (Labeling UI: A labeler calling an admin API route is denied)", async () => {
    const res = await middleware(
      reqAt("/api/admin/users/export", ["eval.label"]),
    );
    expect(res.status).toBe(403);
    expect(res.headers.get("content-type")).toContain("application/json");
    await expect(res.json()).resolves.toBeDefined();
  });

  it("refuses a labeler on an admin-looking path outside /admin (Labeling UI: A labeler opening an admin page is refused)", async () => {
    const res = await middleware(reqAt("/settings", ["eval.label"]));
    expect(passesThrough(res)).toBe(false);
  });

  it("does not treat an expired labeler token as a labeler (Labeling UI: An anonymous visitor is redirected to login)", async () => {
    const token = `${b64u({ alg: "RS256" })}.${b64u({ sub: "l1", scopes: ["eval.label"], exp: nowSec() - 60 })}.sig`;
    const res = await middleware(rawCookieReq("/admin/users", token));
    expect(sentToForbidden(res)).toBe(false);
    expect(res.status).not.toBe(403);
  });

  it("decodes base64url payloads with non-ASCII names and no padding (Labeling UI: A labeler opening an admin page is refused)", async () => {
    const token = `${b64u({ alg: "RS256" })}.${b64u({ sub: "l1", name: "Nguyễn Văn Ạ??>>", scopes: ["eval.label"], exp: nowSec() + 1800 })}.sig`;
    const res = await middleware(rawCookieReq("/admin/users", token));
    expect(sentToForbidden(res)).toBe(true);
  });

  it.each(["garbage", "a.b.c", "a..c", `${b64u({})}.%%%.sig`])(
    "does not crash or refuse on malformed token %s (Labeling UI: An anonymous visitor is redirected to login)",
    async (token) => {
      const res = await middleware(rawCookieReq("/admin/users", token));
      expect(sentToForbidden(res)).toBe(false);
      expect(res.status).not.toBe(403);
    },
  );

  it("ignores a token whose scopes claim is not an array (Labeling UI: A labeler opening an admin page is refused)", async () => {
    const token = `${b64u({ alg: "x" })}.${b64u({ sub: "l1", scopes: "eval.label", exp: nowSec() + 1800 })}.sig`;
    const res = await middleware(rawCookieReq("/admin/users", token));
    expect(res.status).not.toBe(500);
  });

  it("does not treat the buyer session cookie as a labeler (Labeling UI: A buyer account is refused on the labelling screen)", async () => {
    const res = await middleware(
      new NextRequest("http://localhost/admin/users", {
        headers: { cookie: `session=${scopedJwt(["eval.label"])}` },
      }),
    );
    expect(sentToForbidden(res)).toBe(false);
  });
});

describe("labeler denial after a session refresh", () => {
  it.each([
    ["/admin/users", 307],
    ["/api/admin/metrics", 403],
  ])(
    "keeps the rotated cookies when refusing a labeler on %s (Labeling UI: A labeler opening an admin page is refused)",
    async (path, status) => {
      const access = scopedJwt(["eval.label"]);
      refreshSession.mockResolvedValue({ token: access, refreshToken: "R2" });
      const res = await middleware(
        new NextRequest(`http://localhost${path}`, {
          headers: {
            cookie: `admin_session=${jwt(nowSec() - 60)}; admin_refresh=R1`,
          },
        }),
      );
      expect(refreshSession).toHaveBeenCalledWith(
        "R1",
        expect.anything(),
        expect.any(String),
      );
      expect(res.status).toBe(status);
      expect(res.cookies.get("admin_session")?.value).toBe(access);
      expect(res.cookies.get("admin_refresh")?.value).toBe("R2");
    },
  );
});

describe("request id", () => {
  afterEach(() => vi.restoreAllMocks());

  it("the log line, the forwarded header and the refresh call hold one request id", async () => {
    const log = vi.spyOn(console, "log").mockImplementation(() => {});
    const headers = { "x-request-id": "chosen-by-browser" };
    refreshSession.mockResolvedValue({
      token: jwt(nowSec() + 1800),
      refreshToken: "R2",
    });
    const res = await middleware(
      req(`admin_session=${jwt(nowSec() - 60)}; admin_refresh=R1`, headers),
    );
    const id = refreshSession.mock.calls[0]?.[2];
    expect(id).toMatch(/^[0-9a-f-]{36}$/);
    expect(res.headers.get("x-middleware-request-x-request-id")).toBe(id);
    expect(log).toHaveBeenCalledTimes(1);
    expect(log.mock.calls[0]?.[0]).toMatch(new RegExp(` request_id=${id}$`));
  });

  it("the access log holds the path without the query", async () => {
    const log = vi.spyOn(console, "log").mockImplementation(() => {});
    await middleware(req(""));
    expect(log.mock.calls[0]?.[0]).toMatch(
      /^GET \/admin\/users request_id=[0-9a-f-]{36}$/,
    );
  });
});
