import { Code, ConnectError } from "@connectrpc/connect";
import { cookies } from "next/headers";
import { redirect } from "next/navigation";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { ConsentPurpose } from "@fe-platform/contract/platform/identity/v1/identity_pb";

import { acceptSellerTerms } from "./onboarding";

const seen = vi.hoisted(() => ({
  calls: [] as { headers: Headers; message: unknown; method: string }[],
  reply: ((_m: string) => ({})) as (m: string) => unknown,
}));

vi.mock("@connectrpc/connect-node", () => ({
  createConnectTransport: (opts: {
    interceptors?: ((
      next: (r: unknown) => Promise<unknown>,
    ) => (r: unknown) => Promise<unknown>)[];
  }) => ({
    async unary(
      service: unknown,
      method: { name: string },
      _signal: unknown,
      _timeoutMs: number | undefined,
      header: HeadersInit | undefined,
      message: unknown,
    ) {
      const terminal = async (req: { header: Headers }) => {
        seen.calls.push({
          headers: req.header,
          message,
          method: method.name,
        });
        return {
          message: seen.reply(method.name),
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

function jwt(tag: string): string {
  const b = (o: object) =>
    btoa(JSON.stringify(o))
      .replace(/=+$/, "")
      .replace(/\+/g, "-")
      .replace(/\//g, "_");
  return `${b({ alg: "RS256" })}.${b({ sub: "u1", exp: 4102444800, tag })}.sig${tag}`;
}

const OLD = jwt("old");
const NEW = jwt("new");
const VERSION = "2026-11-02";
const SHOP = "Shop An";

async function setCookies() {
  const jar = await cookies();
  return vi.mocked(jar.set).mock.calls as unknown as [
    string,
    string,
    Record<string, unknown>?,
  ][];
}

async function withSession(token: string | null) {
  const jar = await cookies();
  jar.delete("seller_session");
  jar.delete("seller_refresh");
  if (token) jar.set("seller_session", token);
  vi.mocked(jar.set).mockClear();
  vi.mocked(jar.delete).mockClear();
}

beforeEach(async () => {
  vi.clearAllMocks();
  seen.calls = [];
  seen.reply = () => ({ result: { token: NEW } });
  await withSession(OLD);
});

function fail(code: Code, msg = "boom") {
  seen.reply = () => {
    throw new ConnectError(msg, code);
  };
}

describe("acceptSellerTerms consent ledger", () => {
  it("[Accepting seller terms records a ledger row] RecordConsent carries one SELLER_TERMS record after BecomeSeller", async () => {
    await acceptSellerTerms(VERSION, SHOP);
    const consent = seen.calls.filter((c) => c.method === "RecordConsent");
    expect(consent).toHaveLength(1);
    expect(seen.calls[0].method).toBe("BecomeSeller");
    const records = (consent[0].message as { records: unknown[] }).records;
    expect(records).toHaveLength(1);
    expect(records[0]).toMatchObject({
      purpose: ConsentPurpose.SELLER_TERMS,
      granted: true,
      version: VERSION,
      source: "seller_onboarding",
    });
    expect(consent[0].headers.get("authorization")).toMatch(/^Bearer .+/);
    expect(redirect).toHaveBeenCalledWith("/seller/new");
  });

  it("[Accepting seller terms records a ledger row] the displayed version is the recorded version", async () => {
    await acceptSellerTerms("2027-01-01", SHOP);
    const consent = seen.calls.find((c) => c.method === "RecordConsent");
    expect(
      (consent?.message as { records: { version: string }[] }).records[0]
        .version,
    ).toBe("2027-01-01");
  });

  it("[Denied BecomeSeller writes no consent row] permission denied never calls RecordConsent", async () => {
    fail(Code.PermissionDenied, "account restricted");
    const result = await acceptSellerTerms(VERSION, SHOP);
    expect(result).toEqual({ error: "denied" });
    expect(seen.calls.map((c) => c.method)).toEqual(["BecomeSeller"]);
  });

  it("[Denied BecomeSeller writes no consent row] an empty token never calls RecordConsent", async () => {
    seen.reply = () => ({ result: { token: "" } });
    await acceptSellerTerms(VERSION, SHOP);
    expect(seen.calls.some((c) => c.method === "RecordConsent")).toBe(false);
  });

  it("[Consent write failure does not undo seller status] RecordConsent UNAVAILABLE still sets the session cookie and redirects without error", async () => {
    seen.reply = (m) => {
      if (m === "RecordConsent")
        throw new ConnectError("ledger down", Code.Unavailable);
      return { result: { token: NEW } };
    };
    const result = await acceptSellerTerms(VERSION, SHOP);
    expect(seen.calls.some((c) => c.method === "RecordConsent")).toBe(true);
    const sets = await setCookies();
    expect(sets.map((c) => c[0])).toEqual(["seller_session"]);
    expect(sets[0][1]).toBe(NEW);
    expect(redirect).toHaveBeenCalledWith("/seller/new");
    expect(JSON.stringify(result ?? null)).not.toContain("ledger down");
    expect((result as { error?: string } | undefined)?.error ?? "").toBe("");
  });

  it("[Consent write failure does not undo seller status] a non-connect RecordConsent failure is also swallowed", async () => {
    seen.reply = (m) => {
      if (m === "RecordConsent") throw new Error("dns");
      return { result: { token: NEW } };
    };
    await acceptSellerTerms(VERSION, SHOP);
    expect(redirect).toHaveBeenCalledWith("/seller/new");
    expect((await setCookies()).map((c) => c[0])).toEqual(["seller_session"]);
  });
});

describe("acceptSellerTerms", () => {
  it("[Seller onboarding UI: accepting sends the displayed version and updates the session cookie] accept sets only the session cookie and redirects", async () => {
    await acceptSellerTerms(VERSION, SHOP);

    const rpcs = seen.calls.filter((c) => c.method === "BecomeSeller");
    expect(rpcs).toHaveLength(1);
    expect(seen.calls.map((c) => c.method)).toEqual([
      "BecomeSeller",
      "RecordConsent",
      "GetStorefront",
      "UpsertStorefront",
    ]);
    expect(rpcs[0].message).toMatchObject({ termsVersion: VERSION });
    expect(rpcs[0].headers.get("authorization")).toBe(`Bearer ${OLD}`);

    const sets = await setCookies();
    expect(sets.map((c) => c[0])).toEqual(["seller_session"]);
    expect(sets[0][1]).toBe(NEW);
    expect(sets[0][2]).toEqual(
      expect.objectContaining({ httpOnly: true, path: "/" }),
    );
    expect(redirect).toHaveBeenCalledTimes(1);
    expect(redirect).toHaveBeenCalledWith("/seller/new");
  });

  it("[Seller onboarding UI: accepting sends the displayed version and updates the session cookie] a different displayed version is the one sent", async () => {
    await acceptSellerTerms("2027-01-01", SHOP);
    expect(seen.calls[0].message).toMatchObject({ termsVersion: "2027-01-01" });
  });

  it("[Seller onboarding UI: the access token never reaches the client] token is not exposed to the client", async () => {
    const result = await acceptSellerTerms(VERSION, SHOP);
    const body = JSON.stringify(result ?? null);
    expect(body).not.toContain(NEW);
    expect(body).not.toContain("signew");
    expect(body).not.toContain(OLD);
    if (result && typeof result === "object") {
      for (const key of Object.keys(result)) {
        expect(["ok", "error"]).toContain(key);
      }
    }
  });

  it("[Seller onboarding UI: the accept action refuses to run without a session] accept without session sets no cookie", async () => {
    await withSession(null);
    const result = await acceptSellerTerms(VERSION, SHOP);

    expect(seen.calls).toHaveLength(0);
    expect(await setCookies()).toHaveLength(0);
    expect(redirect).not.toHaveBeenCalled();
    expect(result).toMatchObject({ error: expect.any(String) });
    expect((result as { error: string }).error).not.toBe("");
    expect((result as { error: string }).error).not.toBe("denied");
  });

  it("[Seller onboarding UI: an unknown terms version shows an error] invalid terms version shows error and keeps cookies", async () => {
    fail(Code.InvalidArgument, "unknown terms version");
    const result = (await acceptSellerTerms("bogus", SHOP)) as {
      error: string;
    };

    expect(seen.calls).toHaveLength(1);
    expect(result.error).toBeTruthy();
    expect(result.error).not.toBe("denied");
    expect(JSON.stringify(result)).not.toContain("unknown terms version");
    expect(await setCookies()).toHaveLength(0);
    expect(redirect).not.toHaveBeenCalled();
  });

  it("[Seller onboarding UI: an unavailable gateway shows an error] unavailable shows error and keeps cookies", async () => {
    fail(Code.Unavailable, "upstream down");
    const result = (await acceptSellerTerms(VERSION, SHOP)) as {
      error: string;
    };

    expect(result.error).toBeTruthy();
    expect(result.error).not.toBe("denied");
    expect(JSON.stringify(result)).not.toContain("upstream down");
    expect(await setCookies()).toHaveLength(0);
    expect(redirect).not.toHaveBeenCalled();
  });

  it("[Seller onboarding UI: an unavailable gateway shows an error] a non-connect failure shows an error and keeps cookies", async () => {
    seen.reply = () => {
      throw new Error("dns");
    };
    const result = (await acceptSellerTerms(VERSION, SHOP)) as {
      error: string;
    };

    expect(result.error).toBeTruthy();
    expect(result.error).not.toBe("denied");
    expect(await setCookies()).toHaveLength(0);
    expect(redirect).not.toHaveBeenCalled();
  });

  it("[Seller onboarding UI: an expired session on accept goes to login] unauthenticated redirects to login", async () => {
    fail(Code.Unauthenticated, "session revoked");
    await acceptSellerTerms(VERSION, SHOP);

    expect(redirect).toHaveBeenCalledTimes(1);
    expect(redirect).toHaveBeenCalledWith(
      `/login?returnUrl=${encodeURIComponent("/seller/new")}`,
    );
    expect(await setCookies()).toHaveLength(0);
  });

  it("[Seller onboarding UI: a denied acceptance shows the denied notice] permission denied shows fixed denied notice", async () => {
    fail(Code.PermissionDenied, "account restricted");
    const result = await acceptSellerTerms(VERSION, SHOP);

    expect(result).toEqual({ error: "denied" });
    expect(JSON.stringify(result)).not.toContain("account restricted");
    expect(await setCookies()).toHaveLength(0);
    expect(redirect).not.toHaveBeenCalled();
  });

  it("[Seller onboarding UI: an empty token is an error] empty token shows error and keeps cookies", async () => {
    seen.reply = () => ({ result: { token: "" } });
    const result = (await acceptSellerTerms(VERSION, SHOP)) as {
      error: string;
    };

    expect(result.error).toBeTruthy();
    expect(result.error).not.toBe("denied");
    expect(await setCookies()).toHaveLength(0);
    expect(redirect).not.toHaveBeenCalled();
    const jar = await cookies();
    expect(jar.get("seller_session")?.value).toBe(OLD);
  });

  it("[Seller onboarding UI: an empty token is an error] a response without a result is an error", async () => {
    seen.reply = () => ({});
    const result = (await acceptSellerTerms(VERSION, SHOP)) as {
      error: string;
    };

    expect(result.error).toBeTruthy();
    expect(await setCookies()).toHaveLength(0);
    expect(redirect).not.toHaveBeenCalled();
  });
});

describe("acceptSellerTerms shop name", () => {
  type Stored = Record<string, unknown>;
  const saved = () =>
    seen.calls.find((c) => c.method === "UpsertStorefront") as
      | { headers: Headers; message: { storefront: Stored } }
      | undefined;

  it("saves the shop name with the new token before the redirect", async () => {
    seen.reply = (m) => {
      if (m === "GetStorefront") throw new ConnectError("none", Code.NotFound);
      return { result: { token: NEW } };
    };
    vi.mocked(redirect).mockImplementationOnce(() => {
      expect(saved()).toBeDefined();
      return undefined as never;
    });
    await acceptSellerTerms(VERSION, "  Shop An ");
    expect(saved()?.headers.get("authorization")).toBe(`Bearer ${NEW}`);
    expect(saved()?.message.storefront).toMatchObject({
      sellerId: "u1",
      slug: "shop-u1",
      displayName: "Shop An",
    });
    expect(redirect).toHaveBeenCalledWith("/seller/new");
  });

  it("an invalid shop name asks for no seller role", async () => {
    for (const name of ["", "   ", "a".repeat(81), "Shop\u0007An"]) {
      const result = await acceptSellerTerms(VERSION, name);
      expect(result.error).toMatch(/gian hàng/);
    }
    expect(seen.calls).toHaveLength(0);
    expect(await setCookies()).toHaveLength(0);
    expect(redirect).not.toHaveBeenCalled();
  });

  it("a failed shop name still lets the seller in", async () => {
    for (const down of ["GetStorefront", "UpsertStorefront"]) {
      vi.mocked(redirect).mockClear();
      await withSession(OLD);
      seen.reply = (m) => {
        if (m === down)
          throw new ConnectError("listing down", Code.Unavailable);
        return { result: { token: NEW } };
      };
      const result = await acceptSellerTerms(VERSION, SHOP);
      expect((await setCookies())[0][1]).toBe(NEW);
      expect(redirect).toHaveBeenCalledWith("/seller/new");
      expect(JSON.stringify(result ?? null)).not.toContain("listing down");
    }
  });

  it("keeps the other fields of a stored shop", async () => {
    seen.reply = (m) =>
      m === "GetStorefront"
        ? {
            storefront: {
              sellerId: "u1",
              slug: "gom",
              bannerUrl: "https://img/b.png",
              tagline: "Gốm",
              featuredListingIds: ["l1"],
              theme: "teal",
              displayName: "Old",
            },
          }
        : { result: { token: NEW } };
    await acceptSellerTerms(VERSION, SHOP);
    expect(saved()?.message.storefront).toMatchObject({
      sellerId: "u1",
      slug: "gom",
      bannerUrl: "https://img/b.png",
      tagline: "Gốm",
      featuredListingIds: ["l1"],
      theme: "teal",
      displayName: SHOP,
    });
  });
});
