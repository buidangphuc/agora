import { execFileSync } from "node:child_process";
import { join, resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { repo } from "./lib.mjs";

const GOOGLE =
  "https://www.googletagmanager.com https://*.google-analytics.com https://*.analytics.google.com https://region1.google-analytics.com";
const SHOP_ROUTES = "/((?!auth/handoff).*)";
const APPS = [
  { app: "apps/buyer", source: SHOP_ROUTES, shop: true },
  { app: "apps/seller", source: SHOP_ROUTES, shop: true },
  { app: "apps/admin", source: "/:path*", shop: false, store: true },
  { app: "apps/shipping", source: "/:path*", shop: false },
];

const PRINT = `
const { default: config } = await import("./next.config.mjs");
const { headers, webpack, ...rest } = config;
console.log(JSON.stringify({
  headers: await headers(),
  webpack: webpack({ resolve: {} }),
  rest,
}));
`;

function load(app, env) {
  const out = execFileSync("node", ["--input-type=module", "-e", PRINT], {
    cwd: join(repo, app),
    env: { ...process.env, ...env },
    encoding: "utf8",
  });
  return JSON.parse(out);
}

const production = {
  NODE_ENV: "production",
  NEXT_PUBLIC_GTM_ID: "GTM-TEST",
  NEXT_PUBLIC_GATEWAY_URL: "https://api.example.test/v1",
  NEXT_PUBLIC_MEDIA_BASE_URL: "https://media.example.test/images",
};
const development = {
  NODE_ENV: "development",
  NEXT_PUBLIC_GTM_ID: "",
  NEXT_PUBLIC_GATEWAY_URL: "",
  NEXT_PUBLIC_MEDIA_BASE_URL: "",
};

describe.each(APPS)("$app Next config", ({ app, source, shop, store }) => {
  const headersFor = (csp) => [
    {
      source,
      headers: [
        { key: "Content-Security-Policy", value: csp },
        { key: "Referrer-Policy", value: "strict-origin-when-cross-origin" },
        ...(shop ? [] : [{ key: "X-Robots-Tag", value: "noindex, nofollow" }]),
      ],
    },
  ];

  it("sends the production policy", () => {
    const config = load(app, production);
    expect(config.headers).toEqual(
      headersFor(
        shop
          ? `default-src 'self'; script-src 'self' 'unsafe-inline' ${GOOGLE}; style-src 'self' 'unsafe-inline'; connect-src 'self' https://api.example.test https://media.example.test ${GOOGLE}; img-src 'self' data: blob: https://media.example.test ${GOOGLE}; frame-ancestors 'none'`
          : store
            ? "default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; connect-src 'self' https://api.example.test https://media.example.test; img-src 'self' data: blob: https://media.example.test; frame-src 'self' https://media.example.test blob:; frame-ancestors 'none'"
            : "default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; connect-src 'self' https://api.example.test; img-src 'self' data: blob:; frame-ancestors 'none'",
      ),
    );
  });

  it("sends the development policy", () => {
    const config = load(app, development);
    expect(config.headers).toEqual(
      headersFor(
        shop
          ? "default-src 'self'; script-src 'self' 'unsafe-inline' 'unsafe-eval'; style-src 'self' 'unsafe-inline'; connect-src 'self' http://localhost:8080 http://localhost:9000 ws://localhost:* ws://127.0.0.1:*; img-src 'self' data: blob: http://localhost:9000; frame-ancestors 'none'"
          : store
            ? "default-src 'self'; script-src 'self' 'unsafe-inline' 'unsafe-eval'; style-src 'self' 'unsafe-inline'; connect-src 'self' http://localhost:8080 http://localhost:9000 ws://localhost:* ws://127.0.0.1:*; img-src 'self' data: blob: http://localhost:9000; frame-src 'self' http://localhost:9000 blob:; frame-ancestors 'none'"
            : "default-src 'self'; script-src 'self' 'unsafe-inline' 'unsafe-eval'; style-src 'self' 'unsafe-inline'; connect-src 'self' http://localhost:8080 ws://localhost:* ws://127.0.0.1:*; img-src 'self' data: blob:; frame-ancestors 'none'",
      ),
    );
  });

  it("keeps the build options", () => {
    const { webpack, rest } = load(app, production);
    const { outputFileTracingRoot, ...options } = rest;
    expect(resolve(outputFileTracingRoot)).toBe(repo);
    expect(options).toEqual({
      reactStrictMode: true,
      output: "standalone",
      serverExternalPackages: ["@connectrpc/connect-node"],
      transpilePackages: [
        ...(shop ? ["@fe-platform/analytics"] : []),
        "@fe-platform/contract",
        "@fe-platform/gateway-server",
        "@fe-platform/session",
        "@fe-platform/tokens",
        "@fe-platform/ui",
      ],
    });
    expect(webpack).toEqual({
      resolve: {
        extensionAlias: { ".js": [".ts", ".tsx", ".js", ".jsx"] },
      },
    });
  });
});
