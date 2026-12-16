#!/usr/bin/env node
import { existsSync } from "node:fs";
import { resolve } from "node:path";
import { scanTree, walk } from "./index.mjs";

const [command, ...dirs] = process.argv.slice(2);
if (command !== "boundaries") {
  console.error("usage: fe-checks boundaries [dir...]   (default: src)");
  process.exit(2);
}
const cwd = process.cwd();
const roots = (dirs.length > 0 ? dirs : ["src"]).map((d) => resolve(cwd, d));
const missing = roots.filter((d) => !existsSync(d));
if (missing.length > 0) {
  console.error(`fe-checks: no such directory: ${missing.join(", ")}`);
  process.exit(2);
}
const violations = scanTree(
  roots.flatMap((d) => [...walk(d)]),
  cwd,
);
for (const v of violations)
  console.log(`${v.file}:${v.line}  ${v.rule}  ${v.spec}`);
console.log(`\nboundary check: ${violations.length} violation(s)`);
process.exit(violations.length > 0 ? 1 : 0);
