import { Code, ConnectError } from "@connectrpc/connect";
import { afterEach, describe, expect, it, vi } from "vitest";

const inbound = vi.hoisted(() => ({
  headers: null as Record<string, string> | null,
}));

vi.mock("next/headers", () => ({
  headers: async () => {
    if (!inbound.headers) throw new Error("outside a request scope");
    const h = inbound.headers;
    return { get: (k: string) => h[k.toLowerCase()] ?? null };
  },
}));

import {
  AUTHORIZATION_HEADER,
  FORWARDED_FOR_HEADER,
  REQUEST_ID_HEADER,
  USER_AGENT_HEADER,
  anonymousFallbackInterceptor,
  authInterceptor,
} from "./auth";

// Minimal ConnectRPC-style request carrying a Headers bag; the interceptor only
// touches `req.header`.
function makeReq() {
  return { header: new Headers() } as unknown as Parameters<
    ReturnType<ReturnType<typeof authInterceptor>>
  >[0];
}

describe("authInterceptor", () => {
  it("attaches a bearer authorization header when a token is present", async () => {
    const next = vi.fn(async (req) => req);
    const req = makeReq();

    await authInterceptor({ token: "secret-jwt" })(next)(req);

    expect(req.header.get(AUTHORIZATION_HEADER)).toBe("bearer secret-jwt");
    expect(next).toHaveBeenCalledWith(req);
  });

  it("trims the token before building the header", async () => {
    const next = vi.fn(async (req) => req);
    const req = makeReq();

    await authInterceptor({ token: "  padded  " })(next)(req);

    expect(req.header.get(AUTHORIZATION_HEADER)).toBe("bearer padded");
  });

  it("omits the authorization header for anonymous (no token) calls", async () => {
    const next = vi.fn(async (req) => req);
    const req = makeReq();

    await authInterceptor({})(next)(req);

    expect(req.header.has(AUTHORIZATION_HEADER)).toBe(false);
    // still forwards the request
    expect(next).toHaveBeenCalledOnce();
  });

  it("forwards the browser ip and user agent when a client context is given", async () => {
    const next = vi.fn(async (req) => req);
    const req = makeReq();

    await authInterceptor({
      client: { ip: "203.0.113.7", userAgent: "Mozilla/5.0" },
    })(next)(req);

    expect(req.header.get(FORWARDED_FOR_HEADER)).toBe("203.0.113.7");
    expect(req.header.get(USER_AGENT_HEADER)).toBe("Mozilla/5.0");
  });

  it("sends neither header without a client context", async () => {
    const next = vi.fn(async (req) => req);
    const req = makeReq();

    await authInterceptor({ token: "t" })(next)(req);

    expect(req.header.has(FORWARDED_FOR_HEADER)).toBe(false);
    expect(req.header.has(USER_AGENT_HEADER)).toBe(false);
  });

  it("two calls of one page carry the request id of the page", async () => {
    const next = vi.fn(async (req) => req);
    inbound.headers = { "x-request-id": "req-page-1" };
    const [a, b, own] = [makeReq(), makeReq(), makeReq()];
    try {
      await authInterceptor()(next)(a);
      await authInterceptor()(next)(b);
      await authInterceptor({ requestId: "corr-1" })(next)(own);
    } finally {
      inbound.headers = null;
    }
    expect(a.header.get(REQUEST_ID_HEADER)).toBe("req-page-1");
    expect(b.header.get(REQUEST_ID_HEADER)).toBe("req-page-1");
    expect(own.header.get(REQUEST_ID_HEADER)).toBe("corr-1");
  });

  it("generates an x-request-id when none is supplied", async () => {
    const next = vi.fn(async (req) => req);
    const req = makeReq();

    await authInterceptor({ token: "t" })(next)(req);

    expect(req.header.get(REQUEST_ID_HEADER)).toBeTruthy();
  });

  it("uses the provided requestId and preserves a pre-set header", async () => {
    const next = vi.fn(async (req) => req);

    const req1 = makeReq();
    await authInterceptor({ requestId: "corr-123" })(next)(req1);
    expect(req1.header.get(REQUEST_ID_HEADER)).toBe("corr-123");

    const req2 = makeReq();
    req2.header.set(REQUEST_ID_HEADER, "already-here");
    await authInterceptor({ requestId: "ignored" })(next)(req2);
    expect(req2.header.get(REQUEST_ID_HEADER)).toBe("already-here");
  });
});

describe("ambient client IP", () => {
  afterEach(() => {
    inbound.headers = null;
    vi.unstubAllEnvs();
  });

  it("forwards the ambient client IP on every call", async () => {
    vi.stubEnv("TRUSTED_PROXY_HOPS", "1");
    inbound.headers = {
      "x-forwarded-for": "203.0.113.9",
      "user-agent": "Mozilla/5.0",
    };
    const next = vi.fn(async (req) => req);
    const req = makeReq();

    await authInterceptor({})(next)(req);

    expect(req.header.get(FORWARDED_FOR_HEADER)).toBe("203.0.113.9");
    expect(req.header.has(USER_AGENT_HEADER)).toBe(false);
    expect(req.header.has(AUTHORIZATION_HEADER)).toBe(false);
  });

  it("explicit client context takes precedence", async () => {
    vi.stubEnv("TRUSTED_PROXY_HOPS", "1");
    inbound.headers = { "x-forwarded-for": "198.51.100.4" };
    const next = vi.fn(async (req) => req);
    const req = makeReq();

    await authInterceptor({
      client: { ip: "203.0.113.9", userAgent: "AgoraTest/2" },
    })(next)(req);

    expect(req.header.get(FORWARDED_FOR_HEADER)).toBe("203.0.113.9");
    expect(req.header.get(USER_AGENT_HEADER)).toBe("AgoraTest/2");
  });

  it("sends no forwarded-for outside a request", async () => {
    inbound.headers = null;
    const next = vi.fn(async (req) => req);
    const req = makeReq();

    await authInterceptor({ token: "t" })(next)(req);

    expect(req.header.has(FORWARDED_FOR_HEADER)).toBe(false);
    expect(next).toHaveBeenCalledOnce();
  });
});

describe("anonymousFallbackInterceptor", () => {
  const unauthenticated = () =>
    new ConnectError("bad token", Code.Unauthenticated);

  // Mirror the real chain: auth sets the header, fallback sits inside it.
  async function run(
    token: string | undefined,
    transport: (req: { header: Headers }) => Promise<unknown>,
  ) {
    const req = makeReq();
    const fallback = anonymousFallbackInterceptor()(transport as never);
    return authInterceptor({ token })(fallback as never)(req);
  }

  it("retries once without the bearer when the gateway answers Unauthenticated", async () => {
    const seen: (string | null)[] = [];
    const transport = vi.fn(async (req: { header: Headers }) => {
      seen.push(req.header.get(AUTHORIZATION_HEADER));
      if (req.header.has(AUTHORIZATION_HEADER)) throw unauthenticated();
      return "ok";
    });
    await expect(run("stale", transport)).resolves.toBe("ok");
    expect(seen).toEqual(["bearer stale", null]);
  });

  it("does not retry other errors", async () => {
    const transport = vi.fn(async () => {
      throw new ConnectError("down", Code.Unavailable);
    });
    await expect(run("t", transport)).rejects.toMatchObject({
      code: Code.Unavailable,
    });
    expect(transport).toHaveBeenCalledTimes(1);
  });

  it("does not retry an anonymous call that is itself Unauthenticated", async () => {
    const transport = vi.fn(async () => {
      throw unauthenticated();
    });
    await expect(run(undefined, transport)).rejects.toMatchObject({
      code: Code.Unauthenticated,
    });
    expect(transport).toHaveBeenCalledTimes(1);
  });

  it("surfaces the error if the anonymous retry also fails (single retry)", async () => {
    const transport = vi.fn(async () => {
      throw unauthenticated();
    });
    await expect(run("t", transport)).rejects.toMatchObject({
      code: Code.Unauthenticated,
    });
    expect(transport).toHaveBeenCalledTimes(2);
  });
});
