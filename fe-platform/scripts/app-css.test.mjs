import { existsSync, readFileSync } from "node:fs";
import { basename, join, resolve } from "node:path";
import { importsOf } from "@fe-platform/checks";
import { components } from "@fe-platform/tokens";
import postcss from "postcss";
import tailwindcss from "tailwindcss";
import { describe, expect, it } from "vitest";
import { root, walk } from "./lib.mjs";

const repo = resolve(root, "..");
const adapterDir = join(root, "packages/ui/src/adapters");
const APPS = ["team-frontend", "team-frontend-seller", "team-frontend-admin"];

function classesOf(node) {
  if (typeof node === "string") return node.split(/\s+/).filter(Boolean);
  return Object.values(node).flatMap(classesOf);
}

const ADAPTERS = /^@fe-platform\/ui\/adapters\/(\w+)$/;

function adaptersUsedBy(app) {
  const used = new Set();
  const visit = (file) => {
    for (const { spec } of importsOf(readFileSync(file, "utf8"), file)) {
      const name =
        spec.match(ADAPTERS)?.[1] ??
        (file.startsWith(adapterDir) ? spec.match(/^\.\/(\w+)$/)?.[1] : null);
      if (!name || used.has(name)) continue;
      used.add(name);
      const next = join(adapterDir, `${name}.tsx`);
      if (existsSync(next)) visit(next);
    }
  };
  for (const file of walk(join(repo, app, "src"))) {
    if (/\.tsx?$/.test(file)) visit(file);
  }
  return used;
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

  it("scans every adapter the app imports", async () => {
    const { default: config } = await import(
      join(repo, app, "tailwind.config.ts")
    );
    const left = config.content
      .filter((glob) => /^!.*\/adapters\//.test(glob))
      .map((glob) => basename(glob).split(".")[0]);
    const used = adaptersUsedBy(app);
    expect(used).toContain("Button");
    expect(left.filter((name) => used.has(name))).toEqual([]);
  });
});
