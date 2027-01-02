import { fileURLToPath } from "node:url";
import { defineAppConfig } from "@fe-platform/config/next";

export default {
  ...defineAppConfig({
    root: fileURLToPath(new URL("../..", import.meta.url)),
    source: "/((?!auth/handoff).*)",
    analytics: true,
    media: true,
  }),
  redirects: async () =>
    ["q", "status", "page", "cursor"].map((key) => ({
      source: "/seller",
      has: [{ type: "query", key }],
      destination: "/seller/products",
      permanent: false,
    })),
};
