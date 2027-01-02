// @vitest-environment node
import { describe, expect, it } from "vitest";

import nextConfig from "./next.config.mjs";

type Header = { key: string; value: string };
type Rule = { source: string; headers: Header[] };

async function rules(): Promise<Rule[]> {
  const fn = (nextConfig as { headers?: () => Promise<Rule[]> }).headers;
  expect(fn).toBeTypeOf("function");
  return (await (fn as () => Promise<Rule[]>)()) as Rule[];
}

const POLICY = "strict-origin-when-cross-origin";

describe("next.config headers", () => {
  // Scenario: Referrer hygiene: every response carries the policy header
  it("headers() sets Referrer-Policy and keeps CSP", async () => {
    const all = await rules();
    const global = all.filter((r) => r.source === "/((?!auth/handoff).*)");
    expect(global.length).toBeGreaterThan(0);
    const headers = global.flatMap((r) => r.headers);
    const rp = headers.find((h) => h.key === "Referrer-Policy");
    expect(rp?.value).toBe(POLICY);
    const csp = headers.find((h) => h.key === "Content-Security-Policy");
    expect(csp).toBeDefined();
    expect(csp?.value).toContain("default-src 'self'");
  });

  it("forbids framing on every page", async () => {
    const csp = (await rules())
      .filter((r) => r.source === "/((?!auth/handoff).*)")
      .flatMap((r) => r.headers)
      .find((h) => h.key === "Content-Security-Policy");
    expect(csp?.value).toContain("frame-ancestors 'none'");
  });

  it("configures no framing source other than none", async () => {
    const policies = (await rules())
      .flatMap((r) => r.headers)
      .filter((h) => h.key.toLowerCase() === "content-security-policy");
    expect(policies.length).toBeGreaterThan(0);
    for (const { value } of policies) {
      expect(value.match(/frame-ancestors[^;]*/g)).toEqual([
        "frame-ancestors 'none'",
      ]);
    }
  });

  // Scenario: Referrer hygiene: a weaker Referrer-Policy value is not configured
  it("weaker Referrer-Policy is not configured", async () => {
    const all = await rules();
    const entries = all
      .flatMap((r) => r.headers)
      .filter((h) => h.key.toLowerCase() === "referrer-policy");
    expect(entries).toHaveLength(1);
    expect(entries[0].value).toBe(POLICY);
    for (const weak of [
      "unsafe-url",
      "no-referrer-when-downgrade",
      "origin-when-cross-origin",
    ]) {
      expect(JSON.stringify(all)).not.toContain(`"${weak}"`);
      expect(entries[0].value).not.toBe(weak);
    }
  });
});

describe("next.config redirects", () => {
  it("sends the old list address of the overview to the product page", async () => {
    const fn = (
      nextConfig as {
        redirects?: () => Promise<
          {
            source: string;
            destination: string;
            permanent: boolean;
            has?: { type: string; key: string }[];
          }[]
        >;
      }
    ).redirects;
    expect(fn).toBeTypeOf("function");
    const all = await (fn as NonNullable<typeof fn>)();
    const keys = all
      .filter(
        (r) => r.source === "/seller" && r.destination === "/seller/products",
      )
      .flatMap((r) => r.has ?? [])
      .map((h) => `${h.type}:${h.key}`);
    expect(keys).toEqual([
      "query:q",
      "query:status",
      "query:page",
      "query:cursor",
    ]);
    expect(all.every((r) => (r.has?.length ?? 0) === 1)).toBe(true);
  });
});
