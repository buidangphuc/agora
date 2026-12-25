// @vitest-environment node
import { readFileSync } from "node:fs";
import { createRequire } from "node:module";

import {
  colorVar,
  primitives,
  resolveShadows,
  resolveTheme,
} from "@fe-platform/tokens";
import postcss from "postcss";
import tailwindcss from "tailwindcss";
import { describe, expect, it } from "vitest";

import config from "../../tailwind.config";

const globalsCss = readFileSync(
  createRequire(import.meta.url).resolve("@fe-platform/config/shop.css"),
  "utf8",
);

async function build(classes: string): Promise<string> {
  const result = await postcss([
    tailwindcss({
      ...config,
      content: [{ raw: `<div class="${classes}"></div>` }],
    }),
  ]).process(globalsCss, { from: undefined });
  return result.css;
}

/** Value of a declaration inside the first rule whose selector matches. */
function declaration(css: string, selector: string, prop: string) {
  const root = postcss.parse(css);
  let found: string | undefined;
  root.walkRules(selector, (rule) => {
    rule.walkDecls(prop, (decl) => {
      found ??= decl.value;
    });
  });
  return found;
}

const palette = primitives.color as Record<string, string>;
const BRAND = resolveTheme("light")["action-primary"];

function rgbOf(hex: string): string {
  const n = Number.parseInt(hex.slice(1), 16);
  return `rgb(${(n >> 16) & 255} ${(n >> 8) & 255} ${n & 255}`;
}

describe("design tokens", () => {
  it("Tier 1: bg-primary-500 resolves to the platform primary scale", async () => {
    const css = await build("bg-primary-500");
    expect(declaration(css, ".bg-primary-500", "background-color")).toContain(
      rgbOf(palette["primary-500"]),
    );
  });

  it("Tier 2: bg-action-primary reads --color-action-primary, which is the brand colour", async () => {
    const css = await build("bg-action-primary");
    expect(declaration(css, ".bg-action-primary", "background-color")).toBe(
      "color-mix(in srgb, var(--color-action-primary) calc(var(--tw-bg-opacity, 1) * 100%), transparent)",
    );
    expect(declaration(css, ":root", "--color-action-primary")).toBe(BRAND);
    expect(BRAND).toBe(palette["primary-600"]);

    const users = await build("text-action-primary border-action-primary");
    expect(declaration(users, ".text-action-primary", "color")).toContain(
      "var(--color-action-primary)",
    );
    expect(
      declaration(users, ".border-action-primary", "border-color"),
    ).toContain("var(--color-action-primary)");
  });

  it("Tier 2: every platform semantic name is defined on :root and exposed as a colour", async () => {
    const css = await build("");
    const colors = config.theme?.extend?.colors as Record<string, unknown>;
    for (const [name, value] of Object.entries(resolveTheme("light"))) {
      expect(declaration(css, ":root", `--color-${name}`), name).toBe(value);
      expect(colors[name], `colour ${name}`).toBe(colorVar(name));
    }
  });

  it("emits the light theme only: no dark or data-theme block", async () => {
    const css = await build("");
    expect(css).not.toContain("prefers-color-scheme");
    expect(css).not.toContain("data-theme");
  });

  it("exposes the platform shadows", async () => {
    const css = await build("shadow-card shadow-pop");
    expect(declaration(css, ":root", "--shadow-card")).toBe(
      resolveShadows("light").card,
    );
    expect(css).toContain(".shadow-card");
    expect(css).toContain(".shadow-pop");
  });

  it("legacy colour groups and shadows are gone from the config", () => {
    const extend = config.theme?.extend as Record<
      string,
      Record<string, unknown>
    >;
    for (const name of ["gray", "brand", "mall", "shopee"]) {
      expect(extend.colors, name).not.toHaveProperty(name);
    }
    expect(
      Object.keys(extend.boxShadow).filter((k) => k.includes("shopee")),
    ).toEqual([]);
  });

  it("platform utilities for touch height and safe areas exist", async () => {
    const css = await build("min-h-touch pt-safe pb-safe");
    expect(declaration(css, ".min-h-touch", "min-height")).toBe("44px");
    expect(declaration(css, ".pt-safe", "padding-top")).toContain(
      "safe-area-inset-top",
    );
    expect(declaration(css, ".pb-safe", "padding-bottom")).toContain(
      "safe-area-inset-bottom",
    );
  });

  it("Tier 2: every semantic alias is defined on :root and exposed as a colour", async () => {
    const aliases = [
      "action-primary",
      "action-primary-hover",
      "surface-page",
      "surface-card",
      "surface-muted",
      "border-subtle",
      "border-strong",
      "text-primary",
      "text-secondary",
      "text-disabled",
      "text-inverse",
      "danger",
      "promo",
      "success",
      "focus-ring",
    ];
    const css = await build("");
    for (const name of aliases) {
      expect(
        declaration(css, ":root", `--color-${name}`),
        `--color-${name}`,
      ).toBeTruthy();
      const colors = config.theme?.extend?.colors as Record<string, unknown>;
      expect(colors[name], `colour ${name}`).toBe(colorVar(name));
    }
  });

  it("type scale: no generated font-size is below 12px or off the 12/14/16/20/24/30/36 scale", async () => {
    const css = await build(
      "text-xs text-sm text-base text-lg text-xl text-2xl text-3xl text-4xl text-5xl",
    );
    const sizes = new Set<number>();
    postcss.parse(css).walkRules(/^\.text-/, (rule) => {
      rule.walkDecls("font-size", (decl) => {
        sizes.add(Number.parseFloat(decl.value) * 16);
      });
    });
    expect(sizes.size).toBeGreaterThan(0);
    for (const px of sizes) {
      expect([12, 14, 16, 20, 24, 30, 36]).toContain(px);
    }
  });
});
