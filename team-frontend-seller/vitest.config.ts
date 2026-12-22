import { createRequire } from "node:module";
import { fileURLToPath } from "node:url";

import { defineConfig } from "vitest/config";

// Path aliases mirror tsconfig.json ("@/*" -> "./src/*"). `server-only` is a
// marker module whose default entry throws when imported outside an RSC bundle;
// under Vitest we alias it to the package's own empty.js so gateway/action
// modules (which all `import "server-only"`) load cleanly.
export default defineConfig({
  // Next compiles JSX with the automatic runtime (tsconfig keeps jsx: preserve),
  // so tests must do the same or components without `import React` throw.
  oxc: { jsx: { runtime: "automatic" } },
  resolve: {
    alias: {
      "@": fileURLToPath(new URL("./src", import.meta.url)),
      "server-only": createRequire(import.meta.url)
        .resolve("server-only")
        .replace(/index\.js$/, "empty.js"),
    },
  },
  test: {
    environment: "jsdom",
    globals: true,
    setupFiles: ["./vitest.setup.ts"],
    include: ["src/**/*.{test,spec}.{ts,tsx}", "next.config.test.ts"],
  },
});
