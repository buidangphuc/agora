import { existsSync, readFileSync, readdirSync, statSync } from "node:fs";
import { dirname, join, relative, resolve } from "node:path";
import { describe, expect, it } from "vitest";

const SRC = resolve(__dirname, "..");

function walk(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    const path = join(dir, name);
    return statSync(path).isDirectory() ? walk(path) : [path];
  });
}

const sources = walk(SRC).filter(
  (path) => path.endsWith(".tsx") && !path.endsWith(".test.tsx"),
);

function imported(file: string): string[] {
  const text = readFileSync(file, "utf8");
  return [...text.matchAll(/from "((?:@\/|\.)[^"]*)"/g)].flatMap(([, spec]) => {
    const base = spec.startsWith("@/")
      ? join(SRC, spec.slice(2))
      : resolve(dirname(file), spec);
    return [`${base}.tsx`].filter(existsSync);
  });
}

function drawsHeader(file: string, seen = new Set<string>()): boolean {
  if (seen.has(file)) return false;
  seen.add(file);
  if (readFileSync(file, "utf8").includes("<PageHeader")) return true;
  return imported(file).some((next) => drawsHeader(next, seen));
}

describe("page headers", () => {
  it("leaves no hand-made h1 in the admin app", () => {
    const handMade = sources
      .filter((path) => readFileSync(path, "utf8").includes("<h1"))
      .map((path) => relative(SRC, path));
    expect(handMade).toEqual([]);
  });

  it("draws the shared page header on every page of the areas", () => {
    const pages = sources.filter((path) =>
      /\/app\/(admin|label)(\/.*)?\/page\.tsx$/.test(path),
    );
    expect(pages.length).toBeGreaterThan(30);
    const without = pages
      .filter((path) => !drawsHeader(path))
      .map((path) => relative(SRC, path));
    expect(without).toEqual([]);
  });

  it("leaves the side and top padding of a page to the shell", () => {
    const own = sources
      .filter((path) =>
        /className="mx-auto max-w-[^"]*(?<![\w-])p[xytrbl]?-\d/.test(
          readFileSync(path, "utf8"),
        ),
      )
      .map((path) => relative(SRC, path));
    expect(own).toEqual([]);
  });
});
