import { fileURLToPath } from "node:url";
import { defineAppConfig } from "@fe-platform/config/next";

export default defineAppConfig({
  root: fileURLToPath(new URL("../..", import.meta.url)),
  source: "/((?!auth/handoff).*)",
  analytics: true,
  media: true,
});
