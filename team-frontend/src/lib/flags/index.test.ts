import { existsSync, readFileSync, readdirSync, statSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

import { InMemoryProvider, OpenFeature } from "@openfeature/server-sdk";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { FLAG_CHECKOUT_ENABLED, getFlag, isCheckoutEnabled } from "./index.js";

// Replace the real Flipt provider registration with a no-op; each test sets an
// in-memory (fake) provider directly, exercising the real OpenFeature evaluation
// path used in production.
vi.mock("./provider.js", () => ({
  registerFliptProvider: vi.fn(async () => {}),
}));

async function setFlag(value: boolean): Promise<void> {
  await OpenFeature.setProviderAndWait(
    new InMemoryProvider({
      [FLAG_CHECKOUT_ENABLED]: {
        variants: { on: true, off: false },
        defaultVariant: value ? "on" : "off",
        disabled: false,
      },
    }),
  );
}

describe("checkout kill-switch flag (server-side)", () => {
  beforeEach(async () => {
    await OpenFeature.setProviderAndWait(new InMemoryProvider({}));
  });

  it("allows checkout when the flag is ON", async () => {
    await setFlag(true);
    await expect(isCheckoutEnabled()).resolves.toBe(true);
  });

  it("blocks checkout when the flag is OFF", async () => {
    await setFlag(false);
    await expect(isCheckoutEnabled()).resolves.toBe(false);
  });

  it("fails open to the default when the flag is unavailable", async () => {
    // No flag configured → evaluation error → getFlag returns the caller default.
    await OpenFeature.setProviderAndWait(new InMemoryProvider({}));
    await expect(getFlag(FLAG_CHECKOUT_ENABLED, true)).resolves.toBe(true);
    await expect(isCheckoutEnabled()).resolves.toBe(true);
  });
});

const SRC = resolve(dirname(fileURLToPath(import.meta.url)), "../..");
const VALUE_IMPORT =
  /^\s*(?:import|export)\s+(?!type\b)(?:[^"';]*?\sfrom\s+)?["']([^"']+)["']/gm;

function sources(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    const full = join(dir, name);
    if (statSync(full).isDirectory()) return sources(full);
    return /\.tsx?$/.test(name) && !/\.test\./.test(name) ? [full] : [];
  });
}

function resolveImport(from: string, spec: string): string | undefined {
  if (!spec.startsWith(".") && !spec.startsWith("@/")) return undefined;
  const base = spec.startsWith("@/")
    ? join(SRC, spec.slice(2))
    : resolve(dirname(from), spec);
  const stem = base.replace(/\.js$/, "");
  return [`${stem}.ts`, `${stem}.tsx`, join(stem, "index.ts"), base].find(
    (f) => existsSync(f) && statSync(f).isFile(),
  );
}

function flagLeaks(): string[] {
  const queue = sources(SRC).filter((f) =>
    /^["']use client["']/m.test(readFileSync(f, "utf8")),
  );
  const seen = new Set(queue);
  const leaks: string[] = [];
  for (const file of queue) {
    for (const [, spec] of readFileSync(file, "utf8").matchAll(VALUE_IMPORT)) {
      const target = resolveImport(file, spec as string);
      if (/flipt|openfeature/i.test(spec as string)) leaks.push(file);
      if (!target) continue;
      if (target.startsWith(join(SRC, "lib/flags"))) leaks.push(file);
      if (
        seen.has(target) ||
        /^["']use server["']/m.test(readFileSync(target, "utf8"))
      )
        continue;
      seen.add(target);
      queue.push(target);
    }
  }
  return leaks.map((f) => f.slice(SRC.length + 1));
}

describe("flags stay on the server", () => {
  it("no client component reaches the flag module or SDK, and the address is not public", () => {
    expect(flagLeaks()).toEqual([]);
    const dir = join(SRC, "lib/flags");
    expect(readFileSync(join(dir, "index.ts"), "utf8")).toContain(
      'import "server-only";',
    );
    for (const file of sources(dir))
      expect(readFileSync(file, "utf8")).not.toContain("NEXT_PUBLIC_");
  });
});
