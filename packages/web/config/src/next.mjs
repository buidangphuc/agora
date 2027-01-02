const GOOGLE_HOSTS = [
  "https://www.googletagmanager.com",
  "https://*.google-analytics.com",
  "https://*.analytics.google.com",
  "https://region1.google-analytics.com",
];

function originOf(url) {
  try {
    const u = new URL(url);
    return u.protocol === "http:" || u.protocol === "https:" ? u.origin : null;
  } catch {
    return null;
  }
}

function buildCsp({ analytics, media, frames = false }) {
  const google =
    analytics && process.env.NEXT_PUBLIC_GTM_ID?.trim() ? GOOGLE_HOSTS : [];
  const gatewayOrigin = originOf(
    process.env.NEXT_PUBLIC_GATEWAY_URL || "http://localhost:8080",
  );
  const mediaOrigin = media
    ? originOf(
        process.env.NEXT_PUBLIC_MEDIA_BASE_URL ||
          "http://localhost:9000/listing-images",
      )
    : null;
  const dev = process.env.NODE_ENV !== "production";
  const uniq = (xs) => [...new Set(xs.filter(Boolean))];
  const directives = {
    "default-src": ["'self'"],
    "script-src": [
      "'self'",
      "'unsafe-inline'",
      ...(dev ? ["'unsafe-eval'"] : []),
      ...google,
    ],
    "style-src": ["'self'", "'unsafe-inline'"],
    "connect-src": uniq([
      "'self'",
      gatewayOrigin,
      mediaOrigin,
      ...(dev ? ["ws://localhost:*", "ws://127.0.0.1:*"] : []),
      ...google,
    ]),
    "img-src": uniq(["'self'", "data:", "blob:", mediaOrigin, ...google]),
    ...(frames ? { "frame-src": uniq(["'self'", mediaOrigin, "blob:"]) } : {}),
    "frame-ancestors": ["'none'"],
  };
  return Object.entries(directives)
    .map(([k, v]) => `${k} ${v.join(" ")}`)
    .join("; ");
}

export function defineAppConfig({
  root,
  source,
  analytics = false,
  media = false,
  frames = false,
  extraHeaders = [],
}) {
  return {
    reactStrictMode: true,
    output: "standalone",
    outputFileTracingRoot: root,
    serverExternalPackages: ["@connectrpc/connect-node"],
    transpilePackages: [
      ...(analytics ? ["@fe-platform/analytics"] : []),
      "@fe-platform/contract",
      "@fe-platform/gateway-server",
      "@fe-platform/session",
      "@fe-platform/tokens",
      "@fe-platform/ui",
    ],
    async headers() {
      return [
        {
          source,
          headers: [
            {
              key: "Content-Security-Policy",
              value: buildCsp({ analytics, media, frames }),
            },
            {
              key: "Referrer-Policy",
              value: "strict-origin-when-cross-origin",
            },
            ...extraHeaders,
          ],
        },
      ];
    },
    webpack: (config) => {
      config.resolve.extensionAlias = {
        ".js": [".ts", ".tsx", ".js", ".jsx"],
      };
      return config;
    },
  };
}
