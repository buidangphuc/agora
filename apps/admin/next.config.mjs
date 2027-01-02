import { fileURLToPath } from "node:url";
import { defineAppConfig } from "@fe-platform/config/next";

export default defineAppConfig({
  root: fileURLToPath(new URL("../..", import.meta.url)),
  source: "/:path*",
  media: true,
  frames: true,
  extraHeaders: [{ key: "X-Robots-Tag", value: "noindex, nofollow" }],
});
