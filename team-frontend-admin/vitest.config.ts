import { defineAppTests } from "@fe-platform/config/vitest";

export default defineAppTests({
  appUrl: import.meta.url,
  include: ["src/**/*.{test,spec}.{ts,tsx}", "*.test.ts"],
});
