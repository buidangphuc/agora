import { createRequire } from "node:module";
import { fileURLToPath } from "node:url";
import { defineConfig } from "vitest/config";

export function defineAppTests({ appUrl, include }) {
  return defineConfig({
    oxc: { jsx: { runtime: "automatic" } },
    resolve: {
      alias: {
        "@": fileURLToPath(new URL("./src", appUrl)),
        "server-only": createRequire(appUrl)
          .resolve("server-only")
          .replace(/index\.js$/, "empty.js"),
      },
    },
    test: {
      environment: "jsdom",
      globals: true,
      setupFiles: ["./vitest.setup.ts"],
      include,
    },
  });
}
