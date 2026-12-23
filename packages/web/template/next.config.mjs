const nextConfig = {
  reactStrictMode: true,
  serverExternalPackages: ["@connectrpc/connect-node"],
  transpilePackages: [
    "@fe-platform/ui",
    "@fe-platform/tokens",
    "@fe-platform/contract",
    "@fe-platform/gateway-server",
    "@fe-platform/session",
  ],
  webpack(config) {
    config.resolve.extensionAlias = {
      ".js": [".ts", ".tsx", ".js"],
    };
    return config;
  },
};

export default nextConfig;
