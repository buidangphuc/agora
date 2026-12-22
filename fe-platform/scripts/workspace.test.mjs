import { execFileSync } from "node:child_process";
import { existsSync, readFileSync, readdirSync } from "node:fs";
import { join, resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { root } from "./lib.mjs";

const repo = resolve(root, "..");
const APPS = ["team-frontend", "team-frontend-seller", "team-frontend-admin"];
const json = (path) => JSON.parse(readFileSync(join(repo, path), "utf8"));
const lock = json("package-lock.json").packages;

function versionsOf(name) {
  return Object.entries(lock)
    .filter(
      ([path, entry]) => path.endsWith(`node_modules/${name}`) && !entry.link,
    )
    .map(([, entry]) => entry.version);
}

describe("npm workspace", () => {
  it("lists the three apps, fe-platform and its packages and templates", () => {
    expect(json("package.json").workspaces).toEqual([
      ...APPS,
      "fe-platform",
      "fe-platform/packages/*",
      "fe-platform/templates/*",
    ]);
  });

  it("keeps one lockfile and no vendored tarballs", () => {
    const members = [...APPS, "fe-platform"];
    const leftovers = members.flatMap((dir) =>
      ["package-lock.json", "vendor"]
        .map((name) => `${dir}/${name}`)
        .filter((path) => existsSync(join(repo, path))),
    );
    expect(leftovers).toEqual([]);
  });

  it.each(["react", "react-dom", "next", "vitest"])(
    "installs one version of %s",
    (name) => {
      expect(versionsOf(name)).toHaveLength(1);
    },
  );

  it("pins the nwsapi release the select tests need", () => {
    expect(versionsOf("nwsapi")).toEqual(["2.2.28"]);
  });

  it("resolves every @fe-platform package to the workspace, never a registry", () => {
    const entries = Object.entries(lock).filter(([path]) =>
      path.includes("node_modules/@fe-platform/"),
    );
    expect(entries.length).toBeGreaterThan(0);
    expect(entries.filter(([, entry]) => !entry.link)).toEqual([]);
    for (const app of APPS) {
      const { dependencies, devDependencies } = json(`${app}/package.json`);
      const ranges = Object.entries({ ...dependencies, ...devDependencies })
        .filter(([name]) => name.startsWith("@fe-platform/"))
        .map(([, range]) => range);
      expect(new Set(ranges)).toEqual(new Set(["*"]));
    }
  });

  it("typechecks every workspace that has a typecheck script", () => {
    const names = ["packages", "templates"].flatMap((group) =>
      readdirSync(join(root, group))
        .map((dir) => `fe-platform/${group}/${dir}/package.json`)
        .filter((path) => existsSync(join(repo, path)))
        .map(json)
        .filter((pkg) => pkg.scripts?.typecheck)
        .map((pkg) => pkg.name),
    );
    const script = json("fe-platform/package.json").scripts.typecheck;
    expect([...script.matchAll(/-w (\S+)/g)].map((m) => m[1]).sort()).toEqual(
      names.sort(),
    );
    expect(script).not.toContain("--workspaces");
  });

  it.each(APPS)("traces the %s standalone output from the root", (app) => {
    const out = execFileSync(
      "node",
      [
        "--input-type=module",
        "-e",
        'const c = (await import("./next.config.mjs")).default; console.log(c.outputFileTracingRoot);',
      ],
      { cwd: join(repo, app), encoding: "utf8" },
    );
    expect(resolve(out.trim())).toBe(repo);
  });
});
