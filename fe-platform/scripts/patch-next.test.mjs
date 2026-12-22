import { spawnSync } from "node:child_process";
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { afterEach, describe, expect, it } from "vitest";
import { root } from "./lib.mjs";

const dirs = [];
afterEach(() => {
  for (const dir of dirs.splice(0))
    rmSync(dir, { recursive: true, force: true });
});

function run(script, cwd) {
  return spawnSync("node", [join(root, "scripts", script)], {
    cwd,
    encoding: "utf8",
  });
}

function appWithEmptyNext() {
  const dir = mkdtempSync(join(tmpdir(), "patch-next-"));
  dirs.push(dir);
  const next = join(dir, "node_modules/next");
  for (const sub of [
    "next-server",
    "react-dom/cjs",
    "react-dom-experimental/cjs",
  ])
    mkdirSync(join(next, "dist/compiled", sub), { recursive: true });
  writeFileSync(join(next, "package.json"), '{"name":"next"}');
  writeFileSync(join(dir, "package.json"), '{"name":"app"}');
  return dir;
}

describe("patch-next", () => {
  it.each(["team-frontend", "team-frontend-seller", "team-frontend-admin"])(
    "patches the next that %s resolves, and is idempotent",
    (app) => {
      const cwd = resolve(root, "..", app);
      expect(run("patch-next.mjs", cwd).status).toBe(0);
      const again = run("patch-next.mjs", cwd);
      expect(again.status).toBe(0);
      expect(again.stdout).toContain("patch-react-dom-ping: already patched");
      expect(again.stdout).toContain(
        "patch-react-dom-boundary: already patched",
      );
      expect(again.stdout).not.toMatch(/: (patched|unknown) /);
    },
  );

  it.each(["patch-react-dom-ping.mjs", "patch-react-dom-boundary.mjs"])(
    "%s fails when it finds nothing to patch",
    (script) => {
      const out = run(script, appWithEmptyNext());
      expect(out.status).toBe(1);
      expect(out.stderr).toContain("nothing to patch");
    },
  );
});
