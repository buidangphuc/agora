import { join, resolve } from "node:path";
import { components } from "@fe-platform/tokens";
import postcss from "postcss";
import tailwindcss from "tailwindcss";
import { describe, expect, it } from "vitest";
import { root } from "./lib.mjs";

const repo = resolve(root, "..");
const APPS = ["team-frontend", "team-frontend-seller", "team-frontend-admin"];

function classesOf(node) {
  if (typeof node === "string") return node.split(/\s+/).filter(Boolean);
  return Object.values(node).flatMap(classesOf);
}

async function selectors(config, app, globs) {
  const content = globs.map((glob) =>
    glob.startsWith("!")
      ? `!${resolve(repo, app, glob.slice(1))}`
      : resolve(repo, app, glob),
  );
  const { root: css } = await postcss([
    tailwindcss({ ...config, content }),
  ]).process("@tailwind utilities;", { from: undefined });
  const found = new Set();
  css.walkRules((rule) => found.add(rule.selector));
  return found;
}

const UI_SOURCES = [
  "../fe-platform/packages/ui/src/[A-Z]*.tsx",
  "../fe-platform/packages/ui/src/alertBody.tsx",
  "!../fe-platform/packages/ui/src/**/*.test.tsx",
];

describe.each(APPS)("%s Tailwind content", (app) => {
  it("generates every class of the shared packages without help from the app", async () => {
    const { default: config } = await import(
      join(repo, app, "tailwind.config.ts")
    );
    const shared = config.content.filter((glob) => !/^\.\/src\//.test(glob));
    const css = await selectors(config, app, shared);

    const fromUi = await selectors(config, app, UI_SOURCES);
    expect(fromUi.size).toBeGreaterThan(0);
    expect([...fromUi].filter((selector) => !css.has(selector))).toEqual([]);

    const text = [...css].join("\n").replaceAll("\\", "");
    const tokens = [...new Set(classesOf(components))];
    expect(tokens.length).toBeGreaterThan(0);
    expect(tokens.filter((name) => !text.includes(`.${name}`))).toEqual([]);
  });
});
