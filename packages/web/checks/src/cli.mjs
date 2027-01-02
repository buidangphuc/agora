#!/usr/bin/env node
import { existsSync } from "node:fs";
import { resolve } from "node:path";
import { scanTree, walk } from "./index.mjs";
import { runTokenLint } from "./tokens.mjs";
import { scanUiTree } from "./ui.mjs";

const cwd = process.cwd();

function boundaries(dirs) {
  const roots = (dirs.length > 0 ? dirs : ["src"]).map((d) => resolve(cwd, d));
  const missing = roots.filter((d) => !existsSync(d));
  if (missing.length > 0) {
    console.error(`fe-checks: no such directory: ${missing.join(", ")}`);
    return 2;
  }
  const violations = scanTree(
    roots.flatMap((d) => [...walk(d)]),
    cwd,
  );
  for (const v of violations)
    console.log(`${v.file}:${v.line}  ${v.rule}  ${v.spec}`);
  console.log(`\nboundary check: ${violations.length} violation(s)`);
  return violations.length > 0 ? 1 : 0;
}

function ui() {
  const violations = scanUiTree(resolve(cwd, "src"), cwd);
  for (const v of violations) console.log(`${v.file}:${v.line}  ${v.rule}`);
  console.log(`\nui check: ${violations.length} violation(s)`);
  return violations.length > 0 ? 1 : 0;
}

const COMMANDS = {
  boundaries,
  ui,
  tokens: (paths) => runTokenLint(cwd, paths),
};

const [command, ...args] = process.argv.slice(2);
if (!Object.hasOwn(COMMANDS, command ?? "")) {
  console.error(
    "usage: fe-checks boundaries [dir...]   (default: src)\n       fe-checks tokens [path-prefix...] (scans src)\n       fe-checks ui (scans src)",
  );
  process.exit(2);
}
process.exit(COMMANDS[command](args));
