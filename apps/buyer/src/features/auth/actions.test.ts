import { Code, ConnectError } from "@connectrpc/connect";
import { ErrorInfo } from "@fe-platform/contract/errors";
import { reasonText } from "@fe-platform/contract/views/refusals";
import type { CredentialState } from "@fe-platform/session/credentials";
import { cookies, headers } from "next/headers";
import { redirect } from "next/navigation";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { makeClients } from "@/lib/gateway/client";
import { refreshSession } from "@/lib/gateway/refresh";
import { revokeOwnSession } from "@/lib/gateway/revoke";

import { loginAction, logoutAction, registerAction } from "./actions";

vi.hoisted(() => {
  process.env.NEXT_PUBLIC_LEGAL_TERMS_VERSION = "T".repeat(32);
  process.env.NEXT_PUBLIC_PRIVACY_POLICY_VERSION = "2026-11";
});

vi.mock("@/lib/gateway/client", () => ({ makeClients: vi.fn() }));
vi.mock("@/lib/gateway/refresh", () => ({ refreshSession: vi.fn() }));
// Pass-through spy: real revoke behaviour (transport fake below), observable args.
vi.mock("@/lib/gateway/revoke", async (importOriginal) => {
  const orig = await importOriginal<typeof import("@/lib/gateway/revoke")>();
  return { ...orig, revokeOwnSession: vi.fn(orig.revokeOwnSession) };
});

// Fake the connect-node transport at the true boundary: it runs the configured
// interceptors so the bearer that would reach the gateway is observable.
const seen = vi.hoisted(() => ({
  calls: [] as {
    headers: Headers;
    timeoutMs: number | undefined;
    message: unknown;
    method: string;
  }[],
  reply: (() => ({})) as () => unknown,
}));

vi.mock("@connectrpc/connect-node", () => ({
  createConnectTransport: (opts: {
    interceptors?: ((
      next: (r: unknown) => Promise<unknown>,
    ) => (r: unknown) => Promise<unknown>)[];
    defaultTimeoutMs?: number;
  }) => ({
    async unary(
      service: unknown,
      method: { name: string },
      _signal: unknown,
      timeoutMs: number | undefined,
      header: HeadersInit | undefined,
      message: unknown,
    ) {
      const terminal = async (req: { header: Headers }) => {
        seen.calls.push({
          headers: req.header,
          timeoutMs: timeoutMs ?? opts.defaultTimeoutMs,
          message,
          method: method.name,
        });
        return {
          message: seen.reply(),
          header: new Headers(),
          trailer: new Headers(),
        };
      };
      let fn = terminal as (r: never) => Promise<unknown>;
      for (const i of [...(opts.interceptors ?? [])].reverse()) {
        fn = i(fn as never) as never;
      }
      return (await fn({
        header: new Headers(header),
        service,
        method,
        message,
      } as never)) as { message: unknown };
    },
    stream: vi.fn(),
  }),
}));

const initial: CredentialState = { ok: false };
const ACCEPT = { acceptTerms: "on", acceptPrivacy: "on" };

function form(fields: Record<string, string>): FormData {
  return bare({
    acceptTerms: "on",
    acceptPrivacy: "on",
    email: "alice@example.com",
    ...fields,
  });
}

function bare(fields: Record<string, string>): FormData {
  const fd = new FormData();
  for (const [k, v] of Object.entries(fields)) fd.set(k, v);
  return fd;
}

function stubAuth(rpcs: {
  login?: ReturnType<typeof vi.fn>;
  register?: ReturnType<typeof vi.fn>;
}) {
  vi.mocked(makeClients).mockReturnValue({
    auth: { login: vi.fn(), register: vi.fn(), ...rpcs },
  } as never);
}

beforeEach(() => vi.clearAllMocks());

describe("loginAction", () => {
  it("a blocked login asks to wait", async () => {
    const login = vi
      .fn()
      .mockRejectedValue(new ConnectError("slow", Code.ResourceExhausted));
    vi.mocked(makeClients).mockReturnValue({ auth: { login } } as never);
    const res = await loginAction(
      initial,
      form({ identifier: "0912345678", password: "pw" }),
    );
    expect(res).toEqual({
      ok: false,
      error: "Bạn thử sai nhiều lần, vui lòng đợi vài giây rồi thử lại.",
      identifier: "0912345678",
    });
    expect((await cookies()).set).not.toHaveBeenCalled();
  });

  it("stores the session cookie and redirects home on success", async () => {
    stubAuth({
      login: vi.fn().mockResolvedValue({ result: { token: "jwt-123" } }),
    });
    await loginAction(initial, form({ identifier: "alice", password: "pw" }));

    const jar = await cookies();
    expect(jar.set).toHaveBeenCalledWith(
      "session",
      "jwt-123",
      expect.objectContaining({ httpOnly: true, path: "/" }),
    );
    expect(redirect).toHaveBeenCalledWith("/");
  });

  it("names the empty fields without calling the gateway", async () => {
    const res = await loginAction(
      initial,
      form({ identifier: "  ", password: "" }),
    );
    expect(res.ok).toBe(false);
    expect(res.fields).toEqual({
      identifier: "Vui lòng nhập số điện thoại hoặc email.",
      password: "Vui lòng nhập mật khẩu.",
    });
    expect(makeClients).not.toHaveBeenCalled();
    expect(redirect).not.toHaveBeenCalled();
  });

  it("maps Unauthenticated to an invalid-credentials error", async () => {
    stubAuth({
      login: vi
        .fn()
        .mockRejectedValue(new ConnectError("no", Code.Unauthenticated)),
    });
    const res = await loginAction(
      initial,
      form({ identifier: "x", password: "y" }),
    );
    expect(res).toEqual({
      ok: false,
      error: "Số điện thoại, email hoặc mật khẩu không chính xác.",
      identifier: "x",
    });
    expect(redirect).not.toHaveBeenCalled();
  });

  it("returns a connection error for non-Connect failures", async () => {
    stubAuth({ login: vi.fn().mockRejectedValue(new Error("dns")) });
    const res = await loginAction(
      initial,
      form({ identifier: "x", password: "y" }),
    );
    expect(res).toEqual({
      ok: false,
      error: "Không thể kết nối đến máy chủ xác thực.",
      identifier: "x",
    });
  });

  it("errors when the service returns no token", async () => {
    stubAuth({ login: vi.fn().mockResolvedValue({ result: { token: "" } }) });
    const res = await loginAction(
      initial,
      form({ identifier: "x", password: "y" }),
    );
    expect(res).toEqual({
      ok: false,
      error: "Không nhận được phiên đăng nhập.",
      identifier: "x",
    });
  });
});

describe("client context forwarding", () => {
  it("passes the browser ip and user agent to the gateway on login and register", async () => {
    vi.mocked(headers).mockReturnValue(
      new Map([
        ["x-forwarded-for", "203.0.113.7"],
        ["user-agent", "Mozilla/5.0 test"],
      ]) as never,
    );
    stubAuth({
      login: vi.fn().mockResolvedValue({ result: { token: "t" } }),
      register: vi.fn().mockResolvedValue({ result: { token: "t" } }),
    });

    await loginAction(initial, form({ identifier: "alice", password: "pw" }));
    await registerAction(
      initial,
      form({
        phone: "0912345678",
        password: "pass1234",
        role: "buyer",
        ...ACCEPT,
      }),
    );

    const want = {
      client: { ip: "203.0.113.7", userAgent: "Mozilla/5.0 test" },
    };
    expect(makeClients).toHaveBeenNthCalledWith(1, undefined, want);
    expect(makeClients).toHaveBeenNthCalledWith(2, undefined, want);
  });
});

describe("registerAction", () => {
  it("register sends the phone number and the optional display name", async () => {
    const register = vi.fn().mockResolvedValue({ result: { token: "jwt" } });
    stubAuth({ register });
    for (const displayName of ["  An ", ""]) {
      await registerAction(
        initial,
        form({ phone: " 0912 345 678 ", password: "pass", displayName }),
      );
      expect(register.mock.lastCall?.[0]).toMatchObject({
        phone: "0912 345 678",
        displayName: displayName.trim(),
      });
    }
  });

  it.each([
    ["PHONE_INVALID", "phone"],
    ["DISPLAY_NAME_INVALID", "displayName"],
  ])("shows the refusal %s at its field", async (reason, field) => {
    stubAuth({
      register: vi
        .fn()
        .mockRejectedValue(
          new ConnectError("refused", Code.InvalidArgument, undefined, [
            new ErrorInfo({ domain: "identity", reason }),
          ]),
        ),
    });
    const res = await registerAction(
      initial,
      form({ phone: "0912345678", password: "pass" }),
    );
    expect(Object.keys(res.fields ?? {})).toEqual([field]);
  });

  it("validates the phone number and the password before calling the gateway", async () => {
    const res = await registerAction(
      initial,
      form({ phone: "ab", password: "123", ...ACCEPT }),
    );
    expect(res.ok).toBe(false);
    expect(res.error).toBe("Vui lòng kiểm tra lại thông tin đăng ký.");
    expect(res.fields).toEqual({
      phone: "Vui lòng nhập số điện thoại di động Việt Nam hợp lệ.",
      password: "Mật khẩu tối thiểu 4 ký tự.",
    });
    expect(makeClients).not.toHaveBeenCalled();
  });

  it("registers and redirects on success", async () => {
    stubAuth({
      register: vi.fn().mockResolvedValue({ result: { token: "jwt-9" } }),
    });
    await registerAction(
      initial,
      form({
        phone: "0912345678",
        password: "pass",
        role: "seller",
        ...ACCEPT,
      }),
    );
    expect((await cookies()).set).toHaveBeenCalledWith(
      "session",
      "jwt-9",
      expect.objectContaining({ httpOnly: true }),
    );
    expect(redirect).toHaveBeenCalledWith("/");
  });

  it("maps AlreadyExists to a taken-phone error", async () => {
    stubAuth({
      register: vi
        .fn()
        .mockRejectedValue(new ConnectError("dup", Code.AlreadyExists)),
    });
    const res = await registerAction(
      initial,
      form({ phone: "0912345678", password: "pass", ...ACCEPT }),
    );
    expect(res).toEqual({
      ok: false,
      error: "Số điện thoại đã được đăng ký.",
      phone: "0912345678",
      displayName: "",
      email: "alice@example.com",
      fields: { phone: "Số điện thoại đã được đăng ký." },
    });
  });

  it("sends the trimmed email address on Register", async () => {
    const register = vi.fn().mockResolvedValue({ result: { token: "jwt" } });
    stubAuth({ register });
    await registerAction(
      initial,
      form({
        phone: "0912345678",
        password: "pass",
        email: " alice@example.com ",
      }),
    );
    expect(register.mock.calls[0][0]).toMatchObject({
      email: "alice@example.com",
    });
  });

  it.each(["", "alice", "alice@example"])(
    "refuses the email address %j without a Register call",
    async (email) => {
      const register = vi.fn();
      stubAuth({ register });
      const res = await registerAction(
        initial,
        form({ phone: "0912345678", password: "pass", email }),
      );
      expect(res.ok).toBe(false);
      expect(Object.keys(res.fields ?? {})).toEqual(["email"]);
      expect(res.email).toBe(email);
      expect(register).not.toHaveBeenCalled();
    },
  );

  it("shows an address that the server refuses at the field", async () => {
    stubAuth({
      register: vi
        .fn()
        .mockRejectedValue(
          new ConnectError("refused", Code.InvalidArgument, undefined, [
            new ErrorInfo({ domain: "identity", reason: "EMAIL_INVALID" }),
          ]),
        ),
    });
    const res = await registerAction(
      initial,
      form({ phone: "0912345678", password: "pass" }),
    );
    expect(res.fields).toEqual({
      email: "Địa chỉ email không hợp lệ. Hãy nhập lại.",
    });
  });
});

describe("registerAction legal acceptance", () => {
  const STALE =
    "Điều khoản đã được cập nhật. Vui lòng tải lại trang và đồng ý lại.";

  it("[Registering with both boxes checked records two consents] sends both configured versions on Register", async () => {
    const register = vi.fn().mockResolvedValue({ result: { token: "jwt" } });
    stubAuth({ register });
    await registerAction(
      initial,
      form({ phone: "0912345678", password: "pass1234", ...ACCEPT }),
    );
    expect(register).toHaveBeenCalledTimes(1);
    expect(register.mock.calls[0][0]).toMatchObject({
      phone: "0912345678",
      termsVersion: "T".repeat(32),
      privacyVersion: "2026-11",
    });
    expect(redirect).toHaveBeenCalledWith("/");
  });

  it("[Boundary version length] each version string is sent unchanged and is at most 32 characters", async () => {
    const register = vi.fn().mockResolvedValue({ result: { token: "jwt" } });
    stubAuth({ register });
    await registerAction(
      initial,
      form({ phone: "0912345678", password: "pass1234", ...ACCEPT }),
    );
    const req = register.mock.calls[0][0] as {
      termsVersion: string;
      privacyVersion: string;
    };
    expect(req.termsVersion).toBe(process.env.NEXT_PUBLIC_LEGAL_TERMS_VERSION);
    expect(req.privacyVersion).toBe(
      process.env.NEXT_PUBLIC_PRIVACY_POLICY_VERSION,
    );
    expect(req.termsVersion.length).toBeLessThanOrEqual(32);
    expect(req.privacyVersion.length).toBeLessThanOrEqual(32);
  });

  it.each([
    ["acceptTerms", { acceptPrivacy: "on" }],
    ["acceptPrivacy", { acceptTerms: "on" }],
    ["acceptTerms", {}],
  ])(
    "[A forged post without acceptance fields is refused] missing %s makes no Register call",
    async (field, present) => {
      const register = vi.fn();
      stubAuth({ register });
      const res = await registerAction(
        initial,
        bare({ phone: "0912345678", password: "pass1234", ...present }),
      );
      expect(res.ok).toBe(false);
      expect(
        (res.fields as Record<string, string | undefined>)[field],
      ).toBeTruthy();
      expect(register).not.toHaveBeenCalled();
      expect(redirect).not.toHaveBeenCalled();
    },
  );

  it.each([
    ["TERMS_OUTDATED", STALE],
    [
      "PRIVACY_POLICY_OUTDATED",
      reasonText("identity/PRIVACY_POLICY_OUTDATED", "buyer"),
    ],
  ])(
    "[A stale version is reported to the user] INVALID_ARGUMENT on %s shows the reload message and creates no session",
    async (reason, text) => {
      stubAuth({
        register: vi
          .fn()
          .mockRejectedValue(
            new ConnectError("refused", Code.InvalidArgument, undefined, [
              new ErrorInfo({ domain: "identity", reason }),
            ]),
          ),
      });
      const res = await registerAction(
        initial,
        form({ phone: "0912345678", password: "pass1234", ...ACCEPT }),
      );
      expect(res.ok).toBe(false);
      expect(res.error).toBe(text);
      expect(redirect).not.toHaveBeenCalled();
      expect((await cookies()).set).not.toHaveBeenCalledWith(
        "session",
        expect.anything(),
        expect.anything(),
      );
    },
  );
});

describe("logoutAction", () => {
  it("clears the session cookie and redirects home", async () => {
    await logoutAction();
    expect((await cookies()).delete).toHaveBeenCalledWith("session");
    expect(redirect).toHaveBeenCalledWith("/");
  });
});

describe("refresh cookie (frontend-session-continuity)", () => {
  function setCalls(jar: Awaited<ReturnType<typeof cookies>>) {
    return vi.mocked(jar.set).mock.calls as unknown as [
      string,
      string,
      Record<string, unknown>,
    ][];
  }
  const find = (
    calls: [string, string, Record<string, unknown>][],
    name: string,
  ) => calls.find((c) => c[0] === name);

  it("S1: login sets session (3600) and agora_refresh with matching secure", async () => {
    const jar = await cookies();
    vi.mocked(jar.set).mockClear();
    stubAuth({
      login: vi.fn().mockResolvedValue({
        result: { token: "jwt-1", refreshToken: "rt-1" },
      }),
    });
    await loginAction(initial, form({ identifier: "alice", password: "pw" }));

    const calls = setCalls(jar);
    const session = find(calls, "session");
    if (!session) throw new Error("cookie session not set");
    const refresh = find(calls, "agora_refresh");
    if (!refresh) throw new Error("cookie agora_refresh not set");
    expect(session[1]).toBe("jwt-1");
    expect(session[2]).toEqual(expect.objectContaining({ maxAge: 3600 }));
    expect(refresh[1]).toBe("rt-1");
    expect(refresh[2]).toEqual(
      expect.objectContaining({
        httpOnly: true,
        sameSite: "lax",
        path: "/",
        maxAge: 2592000,
      }),
    );
    expect(refresh[2].secure).toBe(session[2].secure);
    expect(redirect).toHaveBeenCalledWith("/");
  });

  it("S2: register sets both cookies with the same attributes", async () => {
    const jar = await cookies();
    vi.mocked(jar.set).mockClear();
    stubAuth({
      register: vi.fn().mockResolvedValue({
        result: { token: "jwt-2", refreshToken: "rt-2" },
      }),
    });
    await registerAction(
      initial,
      form({ phone: "0912345678", password: "pass", role: "buyer" }),
    );

    const calls = setCalls(jar);
    const session = find(calls, "session");
    if (!session) throw new Error("cookie session not set");
    const refresh = find(calls, "agora_refresh");
    if (!refresh) throw new Error("cookie agora_refresh not set");
    expect(session[1]).toBe("jwt-2");
    expect(session[2]).toEqual(expect.objectContaining({ maxAge: 3600 }));
    expect(refresh[1]).toBe("rt-2");
    expect(refresh[2]).toEqual(
      expect.objectContaining({
        httpOnly: true,
        sameSite: "lax",
        path: "/",
        maxAge: 2592000,
      }),
    );
    expect(refresh[2].secure).toBe(session[2].secure);
    expect(redirect).toHaveBeenCalledWith("/");
  });

  it("S3: empty refreshToken sets only session and still redirects (login)", async () => {
    const jar = await cookies();
    vi.mocked(jar.set).mockClear();
    stubAuth({
      login: vi.fn().mockResolvedValue({
        result: { token: "jwt-3", refreshToken: "" },
      }),
    });
    await loginAction(initial, form({ identifier: "alice", password: "pw" }));

    const calls = setCalls(jar);
    expect(find(calls, "session")?.[1]).toBe("jwt-3");
    expect(find(calls, "agora_refresh")).toBeUndefined();
    expect(redirect).toHaveBeenCalledWith("/");
  });

  it("S3: empty refreshToken sets only session and still redirects (register)", async () => {
    const jar = await cookies();
    vi.mocked(jar.set).mockClear();
    stubAuth({
      register: vi.fn().mockResolvedValue({
        result: { token: "jwt-4", refreshToken: "" },
      }),
    });
    await registerAction(
      initial,
      form({ phone: "0912345678", password: "pass", role: "buyer" }),
    );

    const calls = setCalls(jar);
    expect(find(calls, "session")?.[1]).toBe("jwt-4");
    expect(find(calls, "agora_refresh")).toBeUndefined();
    expect(redirect).toHaveBeenCalledWith("/");
  });

  it("S4: failed login sets no cookie and keeps the error message", async () => {
    const jar = await cookies();
    vi.mocked(jar.set).mockClear();
    stubAuth({
      login: vi
        .fn()
        .mockRejectedValue(new ConnectError("no", Code.Unauthenticated)),
    });
    const res = await loginAction(
      initial,
      form({ identifier: "x", password: "y" }),
    );
    expect(jar.set).not.toHaveBeenCalled();
    expect(res).toEqual({
      ok: false,
      error: "Số điện thoại, email hoặc mật khẩu không chính xác.",
      identifier: "x",
    });
  });
});

describe("logoutAction revokes the server session (frontend-session-continuity)", () => {
  const b64 = (o: object) =>
    Buffer.from(JSON.stringify(o)).toString("base64url");
  const jwt = (claims: object) => `h.${b64(claims)}.s`;
  const future = () => Math.floor(Date.now() / 1000) + 3600;
  const past = () => Math.floor(Date.now() / 1000) - 3600;

  async function seed(cookiesToSet: Record<string, string>) {
    const jar = await cookies();
    for (const n of ["session", "agora_refresh"]) jar.delete(n);
    for (const [k, v] of Object.entries(cookiesToSet)) jar.set(k, v);
    vi.mocked(jar.delete).mockClear();
    vi.mocked(jar.set).mockClear();
    return jar;
  }
  function expectCleared(jar: Awaited<ReturnType<typeof cookies>>) {
    expect(jar.delete).toHaveBeenCalledWith("session");
    expect(jar.delete).toHaveBeenCalledWith("agora_refresh");
    expect(redirect).toHaveBeenCalledWith("/");
  }

  beforeEach(() => {
    seen.calls.length = 0;
    seen.reply = () => ({});
  });

  it("Per-app logout: clears only the buyer cookies, never another app’s", async () => {
    const tok = jwt({ sub: "u1", sid: "sess-P", exp: future() });
    const jar = await seed({
      session: tok,
      agora_refresh: "agora_refresh-value",
      seller_session: "seller_session-value",
      seller_refresh: "seller_refresh-value",
      admin_session: "admin_session-value",
      admin_refresh: "admin_refresh-value",
    });

    await logoutAction();

    const deleted = vi.mocked(jar.delete).mock.calls.map((c) => c[0]);
    expect(new Set(deleted)).toEqual(new Set(["session", "agora_refresh"]));
    for (const other of [
      "seller_session",
      "seller_refresh",
      "admin_session",
      "admin_refresh",
    ]) {
      expect(deleted).not.toContain(other);
      expect(deleted).not.toContain(`__Host-${other}`);
    }
    expect(redirect).toHaveBeenCalledWith("/");
  });

  it("S13: usable access token with sid -> RevokeSession(sid) with its bearer, both cookies cleared", async () => {
    const tok = jwt({ sub: "u1", sid: "sess-X", exp: future() });
    const jar = await seed({ session: tok, agora_refresh: "rt" });

    await logoutAction();

    expect(seen.calls).toHaveLength(1);
    expect(seen.calls[0]?.method).toBe("RevokeSession");
    expect(seen.calls[0]?.message).toEqual(
      expect.objectContaining({ sessionId: "sess-X" }),
    );
    expect(seen.calls[0]?.headers.get("authorization")).toBe(`bearer ${tok}`);
    expect(seen.calls[0]?.timeoutMs).toBe(3000);
    expect(refreshSession).not.toHaveBeenCalled();
    expectCleared(jar);
  });

  it("S14: revoke failure is swallowed, cookies cleared, redirect", async () => {
    seen.reply = () => {
      throw new ConnectError("boom", Code.Unavailable);
    };
    const jar = await seed({
      session: jwt({ sid: "sess-X", exp: future() }),
      agora_refresh: "rt",
    });

    await expect(logoutAction()).resolves.toBeUndefined();

    expect(seen.calls).toHaveLength(1);
    expectCleared(jar);
  });

  it("S15: expired access + refresh cookie -> refresh first, revoke with fresh sid and bearer", async () => {
    const fresh = jwt({ sub: "u1", sid: "sess-F", exp: future() });
    vi.mocked(refreshSession).mockResolvedValue({
      token: fresh,
      refreshToken: "rt-2",
    } as never);
    const jar = await seed({
      session: jwt({ sid: "sess-OLD", exp: past() }),
      agora_refresh: "rt-1",
    });

    await logoutAction();

    expect(refreshSession).toHaveBeenCalledWith("rt-1", expect.anything());
    expect(seen.calls).toHaveLength(1);
    expect(seen.calls[0]?.method).toBe("RevokeSession");
    expect(seen.calls[0]?.message).toEqual(
      expect.objectContaining({ sessionId: "sess-F" }),
    );
    expect(seen.calls[0]?.headers.get("authorization")).toBe(`bearer ${fresh}`);
    expect(seen.calls[0]?.timeoutMs).toBe(3000);
    expectCleared(jar);
  });

  it("S15: missing access cookie + refresh cookie takes the refresh path", async () => {
    const fresh = jwt({ sid: "sess-F", exp: future() });
    vi.mocked(refreshSession).mockResolvedValue({ token: fresh } as never);
    const jar = await seed({ agora_refresh: "rt-1" });

    await logoutAction();

    expect(refreshSession).toHaveBeenCalledWith("rt-1", expect.anything());
    expect(seen.calls.map((c) => c.method)).toEqual(["RevokeSession"]);
    expectCleared(jar);
  });

  it("S24: RefreshSession fails -> no revoke, cookies cleared, redirect", async () => {
    vi.mocked(refreshSession).mockRejectedValue(
      new ConnectError("no", Code.Unauthenticated),
    );
    const jar = await seed({ agora_refresh: "rt-1" });

    await expect(logoutAction()).resolves.toBeUndefined();

    expect(seen.calls).toHaveLength(0);
    expectCleared(jar);
  });

  it("S24: refreshed token has no sid -> no revoke, cookies cleared", async () => {
    vi.mocked(refreshSession).mockResolvedValue({
      token: jwt({ sub: "u1", exp: future() }),
    } as never);
    const jar = await seed({ agora_refresh: "rt-1" });

    await logoutAction();

    expect(seen.calls).toHaveLength(0);
    expectCleared(jar);
  });

  it("S24: refresh ok but revoke fails -> swallowed, cookies cleared", async () => {
    vi.mocked(refreshSession).mockResolvedValue({
      token: jwt({ sid: "sess-F", exp: future() }),
    } as never);
    seen.reply = () => {
      throw new ConnectError("boom", Code.Internal);
    };
    const jar = await seed({ agora_refresh: "rt-1" });

    await expect(logoutAction()).resolves.toBeUndefined();

    expectCleared(jar);
  });

  it("S25: no cookies -> no gateway call, both cookies deleted, redirect", async () => {
    const jar = await seed({});

    await logoutAction();

    expect(refreshSession).not.toHaveBeenCalled();
    expect(seen.calls).toHaveLength(0);
    expectCleared(jar);
  });

  it("S25: legacy usable token without sid and no refresh cookie -> no revoke, cleared", async () => {
    const jar = await seed({ session: jwt({ sub: "u1", exp: future() }) });

    await logoutAction();

    expect(refreshSession).not.toHaveBeenCalled();
    expect(seen.calls).toHaveLength(0);
    expectCleared(jar);
  });

  it("S13: legacy usable token without sid (with refresh cookie) -> no revoke call, both cleared", async () => {
    const jar = await seed({
      session: jwt({ sub: "u1", exp: future() }),
      agora_refresh: "rt",
    });

    await logoutAction();

    expect(seen.calls).toHaveLength(0);
    expectCleared(jar);
  });

  it("S17: only the caller's own sid is revoked (no user-supplied id)", async () => {
    await seed({
      session: jwt({ sub: "alice", sid: "alice-sess", exp: future() }),
      agora_refresh: "rt",
    });

    await (logoutAction as unknown as (arg?: unknown) => Promise<void>)(
      "attacker-sess",
    );

    expect(seen.calls).toHaveLength(1);
    expect(seen.calls[0]?.message).toEqual(
      expect.objectContaining({ sessionId: "alice-sess" }),
    );
  });
});

describe("returnUrl redirect (frontend-login-return)", () => {
  it("login redirects to returnUrl", async () => {
    stubAuth({
      login: vi.fn().mockResolvedValue({ result: { token: "jwt" } }),
    });
    await loginAction(
      initial,
      form({
        identifier: "alice",
        password: "pw",
        returnUrl: "/listing/abc?variant=v2",
      }),
    );
    expect(redirect).toHaveBeenCalledTimes(1);
    expect(redirect).toHaveBeenCalledWith("/listing/abc?variant=v2");
  });

  it("login without returnUrl redirects home", async () => {
    stubAuth({
      login: vi.fn().mockResolvedValue({ result: { token: "jwt" } }),
    });
    await loginAction(initial, form({ identifier: "alice", password: "pw" }));
    expect(redirect).toHaveBeenCalledTimes(1);
    expect(redirect).toHaveBeenCalledWith("/");
  });

  it.each([
    "https://evil.example",
    "//evil",
    "/\\evil",
    "/login",
    "javascript:alert(1)",
  ])("login ignores unsafe returnUrl %s", async (bad) => {
    stubAuth({
      login: vi.fn().mockResolvedValue({ result: { token: "jwt" } }),
    });
    await loginAction(
      initial,
      form({ identifier: "alice", password: "pw", returnUrl: bad }),
    );
    expect(redirect).toHaveBeenCalledTimes(1);
    expect(redirect).toHaveBeenCalledWith("/");
  });

  it("failed login keeps the form", async () => {
    stubAuth({
      login: vi
        .fn()
        .mockRejectedValue(new ConnectError("no", Code.Unauthenticated)),
    });
    const res = await loginAction(
      initial,
      form({ identifier: "x", password: "y", returnUrl: "/listing/abc" }),
    );
    expect(res.ok).toBe(false);
    expect(res.error).toBe(
      "Số điện thoại, email hoặc mật khẩu không chính xác.",
    );
    expect(redirect).not.toHaveBeenCalled();
  });

  it("register redirects to returnUrl", async () => {
    stubAuth({
      register: vi.fn().mockResolvedValue({ result: { token: "jwt" } }),
    });
    await registerAction(
      initial,
      form({
        phone: "0912345678",
        password: "pass",
        role: "buyer",
        returnUrl: "/listing/abc",
      }),
    );
    expect(redirect).toHaveBeenCalledTimes(1);
    expect(redirect).toHaveBeenCalledWith("/listing/abc");
  });

  it("register ignores unsafe returnUrl", async () => {
    stubAuth({
      register: vi.fn().mockResolvedValue({ result: { token: "jwt" } }),
    });
    await registerAction(
      initial,
      form({
        phone: "0912345678",
        password: "pass",
        returnUrl: "https://evil.example",
      }),
    );
    expect(redirect).toHaveBeenCalledWith("/");
  });

  it("register already exists keeps the form", async () => {
    stubAuth({
      register: vi
        .fn()
        .mockRejectedValue(new ConnectError("dup", Code.AlreadyExists)),
    });
    const res = await registerAction(
      initial,
      form({
        phone: "0912345678",
        password: "pass",
        returnUrl: "/listing/abc",
      }),
    );
    expect(res.ok).toBe(false);
    expect(res.error).toBe("Số điện thoại đã được đăng ký.");
    expect(redirect).not.toHaveBeenCalled();
  });
});

describe("auth event cookie (loop events)", () => {
  const EVT = "agora_auth_evt";
  const evtCalls = async () =>
    vi.mocked((await cookies()).set).mock.calls.filter((c) => c[0] === EVT);

  it("register success sets the sign_up event cookie", async () => {
    stubAuth({
      register: vi.fn().mockResolvedValue({ result: { token: "jwt-9" } }),
    });
    await registerAction(
      initial,
      form({ phone: "0912345678", password: "pass", role: "buyer" }),
    );
    const jar = await cookies();
    const calls = await evtCalls();
    expect(calls).toHaveLength(1);
    expect(calls[0][1]).toBe("sign_up");
    expect(calls[0][2]).toEqual(
      expect.objectContaining({
        maxAge: 60,
        sameSite: "lax",
        path: "/",
        httpOnly: false,
      }),
    );
    const sets = vi.mocked(jar.set);
    const order = (name: string) =>
      sets.mock.invocationCallOrder[
        sets.mock.calls.findIndex((c) => c[0] === name)
      ];
    expect(order("session")).toBeLessThan(order(EVT));
    expect(order(EVT)).toBeLessThan(
      vi.mocked(redirect).mock.invocationCallOrder[0],
    );
    expect(redirect).toHaveBeenCalledWith("/");
  });

  it("login success sets the login event cookie", async () => {
    stubAuth({
      login: vi.fn().mockResolvedValue({ result: { token: "jwt-123" } }),
    });
    await loginAction(initial, form({ identifier: "alice", password: "pw" }));
    const jar = await cookies();
    const calls = await evtCalls();
    expect(calls).toHaveLength(1);
    expect(calls[0][1]).toBe("login");
    expect(calls[0][2]).toEqual(
      expect.objectContaining({
        maxAge: 60,
        sameSite: "lax",
        path: "/",
        httpOnly: false,
      }),
    );
    const sets = vi.mocked(jar.set);
    const order = (name: string) =>
      sets.mock.invocationCallOrder[
        sets.mock.calls.findIndex((c) => c[0] === name)
      ];
    expect(order("session")).toBeLessThan(order(EVT));
    expect(order(EVT)).toBeLessThan(
      vi.mocked(redirect).mock.invocationCallOrder[0],
    );
    expect(redirect).toHaveBeenCalledWith("/");
  });

  it("failures never set the event cookie", async () => {
    const login = (
      rpc: ReturnType<typeof vi.fn>,
      fields: Record<string, string>,
    ) => {
      stubAuth({ login: rpc });
      return loginAction(initial, form(fields));
    };
    const register = (
      rpc: ReturnType<typeof vi.fn>,
      fields: Record<string, string>,
    ) => {
      stubAuth({ register: rpc });
      return registerAction(initial, form(fields));
    };
    const ok = { phone: "0912345678", password: "pass1234" };

    await login(vi.fn(), { phone: "  ", password: "" });
    await login(
      vi.fn().mockRejectedValue(new ConnectError("no", Code.Unauthenticated)),
      ok,
    );
    await login(vi.fn().mockRejectedValue(new Error("dns")), ok);
    await login(vi.fn().mockResolvedValue({ result: { token: "" } }), ok);

    await register(vi.fn(), { phone: "ab", password: "1" });
    await register(
      vi.fn().mockRejectedValue(new ConnectError("dup", Code.AlreadyExists)),
      ok,
    );
    await register(vi.fn().mockRejectedValue(new Error("boom")), ok);
    await register(vi.fn().mockResolvedValue({ result: { token: "" } }), ok);

    expect(await evtCalls()).toHaveLength(0);
    expect(redirect).not.toHaveBeenCalled();
  });
});

describe("login enforcement refusals (frontend-user-enforcement)", () => {
  const REFUSAL =
    "Tài khoản của bạn đã bị khóa. Vui lòng liên hệ bộ phận hỗ trợ.";

  async function loginWith(err: unknown) {
    const jar = await cookies();
    vi.mocked(jar.set).mockClear();
    stubAuth({ login: vi.fn().mockRejectedValue(err) });
    const res = await loginAction(
      initial,
      form({ identifier: "x", password: "y" }),
    );
    return { res, jar };
  }

  it.each([
    ["suspended", "user suspended until 2026-10-20"],
    ["banned", "user banned"],
  ])(
    "Users UI: Suspended user sees the fixed refusal - maps permission denied to the fixed refusal (%s)",
    async (_n, raw) => {
      const { res, jar } = await loginWith(
        new ConnectError(raw, Code.PermissionDenied),
      );
      expect(res).toEqual({ ok: false, error: REFUSAL, identifier: "x" });
      expect(res.error).not.toContain("2026");
      expect(res.error).not.toContain(raw);
      expect(jar.set).not.toHaveBeenCalledWith(
        "session",
        expect.anything(),
        expect.anything(),
      );
      expect(redirect).not.toHaveBeenCalled();
    },
  );

  it("Users UI: Wrong password keeps the credentials message - wrong password keeps the credentials message", async () => {
    const { res, jar } = await loginWith(
      new ConnectError("no", Code.Unauthenticated),
    );
    expect(res).toEqual({
      ok: false,
      error: "Số điện thoại, email hoặc mật khẩu không chính xác.",
      identifier: "x",
    });
    expect(jar.set).not.toHaveBeenCalledWith(
      "session",
      expect.anything(),
      expect.anything(),
    );
  });

  it("Users UI: Other login failures are unchanged - other failures keep the generic message", async () => {
    const { res, jar } = await loginWith(
      new ConnectError("down", Code.Unavailable),
    );
    expect(res.ok).toBe(false);
    expect(res.error).toBe(
      "Đăng nhập không thành công: Có lỗi xảy ra. Vui lòng tải lại trang và thử lại.",
    );
    expect(res.error).not.toBe(REFUSAL);
    expect(jar.set).not.toHaveBeenCalledWith(
      "session",
      expect.anything(),
      expect.anything(),
    );
  });
});

describe("auth event cookie Secure (frontend-cookie-secure)", () => {
  const EVT = "agora_auth_evt";
  const hdrs = (h: Record<string, string> = {}) =>
    vi.mocked(headers).mockReturnValue(new Headers(h) as never);
  const evt = async () => {
    const calls = vi
      .mocked((await cookies()).set)
      .mock.calls.filter((c) => c[0] === EVT);
    expect(calls).toHaveLength(1);
    return calls[0] as unknown as [string, string, Record<string, unknown>];
  };
  const doLogin = async () => {
    stubAuth({
      login: vi
        .fn()
        .mockResolvedValue({ result: { token: "jwt", refreshToken: "rt" } }),
    });
    await loginAction(initial, form({ identifier: "alice", password: "pw" }));
  };
  const doRegister = async () => {
    stubAuth({
      register: vi
        .fn()
        .mockResolvedValue({ result: { token: "jwt", refreshToken: "rt" } }),
    });
    await registerAction(
      initial,
      form({
        phone: "0912345678",
        password: "pass1234",
        role: "buyer",
        ...ACCEPT,
      }),
    );
  };
  const sets = async (name: string) =>
    vi
      .mocked((await cookies()).set)
      .mock.calls.filter((c) => c[0] === name) as unknown as [
      string,
      string,
      Record<string, unknown>,
    ][];

  beforeEach(async () => {
    vi.mocked((await cookies()).set).mockClear();
    hdrs();
  });
  afterEach(() => vi.unstubAllEnvs());

  it("Cookie secure: forced on without proxy header - login sets all three cookies Secure", async () => {
    vi.stubEnv("COOKIE_SECURE", "true");
    await doLogin();
    for (const name of ["session", "agora_refresh", EVT]) {
      const c = await sets(name);
      expect(c, name).toHaveLength(1);
      expect(c[0][2].secure, name).toBe(true);
    }
  });

  it("Cookie secure: forced on without proxy header - sign_up sets the event cookie Secure", async () => {
    vi.stubEnv("COOKIE_SECURE", "true");
    await doRegister();
    expect((await evt())[2].secure).toBe(true);
  });

  it("Cookie secure: forced on beats a client header - event cookie Secure on http header", async () => {
    vi.stubEnv("COOKIE_SECURE", "true");
    hdrs({ "x-forwarded-proto": "http" });
    await doLogin();
    expect((await evt())[2].secure).toBe(true);
  });

  it("Cookie secure: unset keeps the proxy rule - https header makes all three cookies Secure", async () => {
    vi.stubEnv("COOKIE_SECURE", "");
    hdrs({ "x-forwarded-proto": "https" });
    await doLogin();
    for (const name of ["session", "agora_refresh", EVT]) {
      const c = await sets(name);
      expect(c, name).toHaveLength(1);
      expect(c[0][2].secure, name).toBe(true);
    }
  });

  it("Cookie secure: unset and plain http - no cookie is Secure (login and sign_up)", async () => {
    vi.stubEnv("COOKIE_SECURE", "");
    await doLogin();
    for (const name of ["session", "agora_refresh", EVT]) {
      const c = await sets(name);
      expect(c, name).toHaveLength(1);
      expect(c[0][2].secure, name).toBe(false);
    }
    expect((await sets("session"))[0][2].maxAge).toBe(3600);
    vi.mocked((await cookies()).set).mockClear();
    await doRegister();
    expect((await evt())[2].secure).toBeFalsy();
  });

  it.each([
    ["true", "login", {}],
    ["", "login", {}],
    ["true", "sign_up", {}],
    ["", "sign_up", { "x-forwarded-proto": "https" }],
  ])(
    "Cookie secure: auth event attributes unchanged (COOKIE_SECURE=%j, %s)",
    async (env, kind, h) => {
      vi.stubEnv("COOKIE_SECURE", env);
      hdrs(h);
      await (kind === "login" ? doLogin() : doRegister());
      const [, value, opts] = await evt();
      expect(value).toBe(kind);
      expect(opts).toEqual(
        expect.objectContaining({
          maxAge: 60,
          sameSite: "lax",
          path: "/",
          httpOnly: false,
        }),
      );
      expect(opts.httpOnly).not.toBe(true);
    },
  );

  it("Cookie secure: failed login sets no auth event (error) even when forced on", async () => {
    vi.stubEnv("COOKIE_SECURE", "true");
    stubAuth({
      login: vi
        .fn()
        .mockRejectedValue(new ConnectError("no", Code.Unauthenticated)),
    });
    await loginAction(initial, form({ identifier: "x", password: "y" }));
    expect(await sets(EVT)).toHaveLength(0);
    expect(redirect).not.toHaveBeenCalled();
  });
});

describe("logoutAction client context (frontend-session-client-context)", () => {
  const b64 = (o: object) =>
    Buffer.from(JSON.stringify(o)).toString("base64url");
  const jwt = (claims: object) => `h.${b64(claims)}.s`;
  const future = () => Math.floor(Date.now() / 1000) + 3600;
  const past = () => Math.floor(Date.now() / 1000) - 3600;

  async function seed(c: Record<string, string>) {
    const jar = await cookies();
    for (const n of ["session", "agora_refresh"]) jar.delete(n);
    for (const [k, v] of Object.entries(c)) jar.set(k, v);
  }

  beforeEach(() => {
    seen.calls.length = 0;
    seen.reply = () => ({});
    vi.stubEnv("TRUSTED_PROXY_HOPS", "1");
  });
  afterEach(() => {
    vi.unstubAllEnvs();
  });

  it("Session client context: logout refresh and revoke forward IP and UA", async () => {
    vi.mocked(headers).mockReturnValue(
      new Headers({
        "x-forwarded-for": "203.0.113.9",
        "user-agent": "AgoraTest/2",
      }) as never,
    );
    const fresh = jwt({ sub: "u1", sid: "sess-F", exp: future() });
    vi.mocked(refreshSession).mockResolvedValue({ token: fresh } as never);
    await seed({
      session: jwt({ sid: "sess-OLD", exp: past() }),
      agora_refresh: "rt-1",
    });

    await logoutAction();

    const ctx = { ip: "203.0.113.9", userAgent: "AgoraTest/2" };
    expect(refreshSession).toHaveBeenCalledWith("rt-1", ctx);
    expect(revokeOwnSession).toHaveBeenCalledWith("sess-F", fresh, ctx);
    expect(seen.calls[0]?.headers.get("authorization")).toBe(`bearer ${fresh}`);
  });

  it("Session client context: logout with a usable token forwards context to revoke only", async () => {
    vi.mocked(headers).mockReturnValue(
      new Headers({
        "x-forwarded-for": "6.6.6.6, 198.51.100.4",
        "user-agent": "AgoraTest/2",
      }) as never,
    );
    const tok = jwt({ sub: "u1", sid: "sess-X", exp: future() });
    await seed({ session: tok, agora_refresh: "rt" });

    await logoutAction();

    expect(refreshSession).not.toHaveBeenCalled();
    expect(revokeOwnSession).toHaveBeenCalledWith("sess-X", tok, {
      ip: "198.51.100.4",
      userAgent: "AgoraTest/2",
    });
  });

  it("Session client context: missing headers still refresh and revoke with an empty context (boundary)", async () => {
    vi.mocked(headers).mockReturnValue(new Headers() as never);
    const fresh = jwt({ sid: "sess-F", exp: future() });
    vi.mocked(refreshSession).mockResolvedValue({ token: fresh } as never);
    await seed({ agora_refresh: "rt-1" });

    await logoutAction();

    expect(refreshSession).toHaveBeenCalledWith("rt-1", {});
    expect(revokeOwnSession).toHaveBeenCalledWith("sess-F", fresh, {});
  });

  it("Session client context: refresh failure behaviour unchanged (error) - logout still clears cookies", async () => {
    vi.mocked(headers).mockReturnValue(
      new Headers({
        "x-forwarded-for": "203.0.113.9",
        "user-agent": "AgoraTest/2",
      }) as never,
    );
    vi.mocked(refreshSession).mockRejectedValue(
      new ConnectError("bad", Code.Unauthenticated),
    );
    await seed({
      session: jwt({ sid: "s", exp: past() }),
      agora_refresh: "rt-1",
    });
    const jar = await cookies();

    await expect(logoutAction()).resolves.toBeUndefined();

    expect(refreshSession).toHaveBeenCalledWith("rt-1", {
      ip: "203.0.113.9",
      userAgent: "AgoraTest/2",
    });
    expect(revokeOwnSession).not.toHaveBeenCalled();
    expect(jar.delete).toHaveBeenCalledWith("session");
    expect(jar.delete).toHaveBeenCalledWith("agora_refresh");
  });
});

describe("registerAction referral attribution (frontend-referral-invite)", () => {
  async function seedRef(value: string) {
    (await cookies()).set("agora_ref", value);
    vi.mocked((await cookies()).set).mockClear();
  }

  function okRegister() {
    const register = vi.fn().mockResolvedValue({ result: { token: "jwt-r" } });
    stubAuth({ register });
    return register;
  }

  function sentCode(register: ReturnType<typeof vi.fn>): unknown {
    return (register.mock.calls[0][0] as { referralCode?: string })
      .referralCode;
  }

  async function refDeletes() {
    return vi
      .mocked((await cookies()).delete)
      .mock.calls.filter((c) => c[0] === "agora_ref");
  }

  beforeEach(async () => {
    (await cookies()).delete("agora_ref");
    vi.clearAllMocks();
  });

  it("S10 sends the ref field as referral_code and redirects home", async () => {
    const register = okRegister();
    await registerAction(
      initial,
      form({ phone: "0912345678", password: "pass1234", ref: "ABC123" }),
    );
    expect(register).toHaveBeenCalledWith(
      expect.objectContaining({
        phone: "0912345678",
        referralCode: "ABC123",
      }),
    );
    expect(redirect).toHaveBeenCalledWith("/");
  });

  it("S10 trims the ref field and keeps its case", async () => {
    const register = okRegister();
    await registerAction(
      initial,
      form({ phone: "0912345678", password: "pass1234", ref: "  aBc_1-Z  " }),
    );
    expect(sentCode(register)).toBe("aBc_1-Z");
  });

  it("S11 falls back to the cookie and deletes it after success", async () => {
    await seedRef("ABC123");
    const register = okRegister();
    await registerAction(
      initial,
      form({ phone: "0912345678", password: "pass1234" }),
    );
    expect(sentCode(register)).toBe("ABC123");
    expect(await refDeletes()).toHaveLength(1);
    expect(redirect).toHaveBeenCalledWith("/");
  });

  it("S11 deletes the cookie after success even when the field was used", async () => {
    await seedRef("OLD1");
    okRegister();
    await registerAction(
      initial,
      form({ phone: "0912345678", password: "pass1234", ref: "NEW1" }),
    );
    expect(await refDeletes()).toHaveLength(1);
  });

  it("S12 the field wins over the cookie", async () => {
    await seedRef("OLD1");
    const register = okRegister();
    await registerAction(
      initial,
      form({ phone: "0912345678", password: "pass1234", ref: "NEW1" }),
    );
    expect(sentCode(register)).toBe("NEW1");
  });

  it.each([
    ["has a space and bang", "bad code!"],
    ["is 33 chars", "A".repeat(33)],
    ["is blank", "   "],
  ])(
    "S13 a ref field that %s is ignored and register still succeeds",
    async (_n, ref) => {
      const register = okRegister();
      await registerAction(
        initial,
        form({ phone: "0912345678", password: "pass1234", ref }),
      );
      expect(sentCode(register) ?? "").toBe("");
      expect(redirect).toHaveBeenCalledWith("/");
    },
  );

  it("S13 a 32-char field is accepted at the boundary", async () => {
    const register = okRegister();
    const ref = "a".repeat(32);
    await registerAction(
      initial,
      form({ phone: "0912345678", password: "pass1234", ref }),
    );
    expect(sentCode(register)).toBe(ref);
  });

  it("S13 an invalid field falls through to a valid cookie", async () => {
    await seedRef("COOK1");
    const register = okRegister();
    await registerAction(
      initial,
      form({ phone: "0912345678", password: "pass1234", ref: "bad code!" }),
    );
    expect(sentCode(register)).toBe("COOK1");
  });

  it("S13 an invalid cookie is ignored and not sent", async () => {
    await seedRef("bad code!");
    const register = okRegister();
    await registerAction(
      initial,
      form({ phone: "0912345678", password: "pass1234" }),
    );
    expect(sentCode(register) ?? "").toBe("");
    expect(redirect).toHaveBeenCalledWith("/");
  });

  it("S14 a failed register returns the taken-phone error and keeps the cookie", async () => {
    await seedRef("ABC123");
    stubAuth({
      register: vi
        .fn()
        .mockRejectedValue(new ConnectError("dup", Code.AlreadyExists)),
    });
    const res = await registerAction(
      initial,
      form({ phone: "0912345678", password: "pass1234", ref: "ABC123" }),
    );
    expect(res.error).toBe("Số điện thoại đã được đăng ký.");
    expect(await refDeletes()).toHaveLength(0);
    expect((await cookies()).get("agora_ref")).toEqual({
      name: "agora_ref",
      value: "ABC123",
    });
  });

  it("S14 a register without a session token also keeps the cookie", async () => {
    await seedRef("ABC123");
    stubAuth({
      register: vi.fn().mockResolvedValue({ result: { token: "" } }),
    });
    const res = await registerAction(
      initial,
      form({ phone: "0912345678", password: "pass1234" }),
    );
    expect(res.ok).toBe(false);
    expect(await refDeletes()).toHaveLength(0);
  });

  it("S15 no field and no cookie sends an empty code and touches no agora_ref cookie", async () => {
    const register = okRegister();
    await registerAction(
      initial,
      form({ phone: "0912345678", password: "pass1234" }),
    );
    expect(sentCode(register) ?? "").toBe("");
    expect(await refDeletes()).toHaveLength(0);
    const sets = vi
      .mocked((await cookies()).set)
      .mock.calls.filter((c) => c[0] === "agora_ref");
    expect(sets).toHaveLength(0);
  });

  it("S16 returnUrl is honoured together with ref", async () => {
    const register = okRegister();
    await registerAction(
      initial,
      form({
        phone: "0912345678",
        password: "pass1234",
        ref: "ABC123",
        returnUrl: "/cart",
      }),
    );
    expect(sentCode(register)).toBe("ABC123");
    expect(redirect).toHaveBeenCalledWith("/cart");
  });

  it("S16 an unsafe returnUrl still falls back to / while ref is sent", async () => {
    const register = okRegister();
    await registerAction(
      initial,
      form({
        phone: "0912345678",
        password: "pass1234",
        ref: "ABC123",
        returnUrl: "https://evil.example",
      }),
    );
    expect(sentCode(register)).toBe("ABC123");
    expect(redirect).toHaveBeenCalledWith("/");
  });
});
