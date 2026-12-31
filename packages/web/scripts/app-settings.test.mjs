import { readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { repo } from "./lib.mjs";

const APPS = ["buyer", "seller", "admin", "shipping"];
const text = (path) => readFileSync(join(repo, path), "utf8");

const buildArgs = (app) =>
  [...text(`apps/${app}/Dockerfile`).matchAll(/^ARG (NEXT_PUBLIC_\w+)/gm)].map(
    (m) => m[1],
  );

const settings = (app) =>
  new Map(
    [
      ...text(`apps/${app}/README.md`).matchAll(
        /^\| `([A-Z][A-Z0-9_]+)` \| (build|runtime) \|/gm,
      ),
    ].map((m) => [m[1], m[2]]),
  );

function service(app) {
  const block = text("infra/compose/services.yaml").match(
    new RegExp(`^  ${app}:\\n((?:    .*\\n|\\n)+)`, "m"),
  )?.[1];
  const [build, environment] = block.split(/^ {4}environment:\n/m);
  return { build, environment };
}

describe.each(APPS)("settings of the %s app", (app) => {
  it("lists every build argument as build and every other public setting as runtime", () => {
    const table = settings(app);
    const args = buildArgs(app);
    expect(args.length).toBeGreaterThan(0);
    expect(args.filter((name) => table.get(name) !== "build")).toEqual([]);
    const other = [...table].filter(
      ([name, when]) =>
        name.startsWith("NEXT_PUBLIC_") &&
        when === "build" &&
        !args.includes(name),
    );
    expect(other).toEqual([]);
    expect(table.has("GATEWAY_URL")).toBe(true);
    expect(table.has("OTEL_SERVICE_NAME")).toBe(false);
  });

  it("passes build settings as build arguments only", () => {
    const { build, environment } = service(app);
    expect(environment).toContain("GATEWAY_URL=http://gateway:8080");
    expect(buildArgs(app).filter((n) => environment.includes(n))).toEqual([]);
    const url = {
      buyer: "NEXT_PUBLIC_SITE_URL",
      seller: "NEXT_PUBLIC_BUYER_APP_URL",
    }[app];
    if (url) expect(build).toContain(`${url}: "http://localhost:3000"`);
  });
});
