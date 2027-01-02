#!/usr/bin/env node
/**
 * Backports a React fix into the react-dom that Next 15.5 vendors.
 *
 * Bug: a host element that suspends after it claimed its server node (its child
 * is a lazy Flight reference that is not read yet) is replayed without moving
 * the hydration cursor back. The replay tries to claim the element's own first
 * child, React reports error 418 and renders the tree again on the client, and
 * the streaming scripts of the server then fail on the removed nodes
 * ("Cannot read properties of null (reading 'parentNode')"). React 19.3
 * rewinds the cursor in replayBeginWork; this applies the same change.
 *
 * Idempotent. Exits 1 if a file matches neither the buggy nor the fixed form,
 * so a Next upgrade forces a re-check.
 */
import { existsSync, readFileSync } from "node:fs";
import { join, relative } from "node:path";
import { nextCompiledDir, replaceFile } from "./patch-lib.mjs";

const compiled = nextCompiledDir();

const FILES = ["react-dom", "react-dom-experimental"].flatMap((pkg) =>
  [
    "react-dom-client.production.js",
    "react-dom-client.development.js",
    "react-dom-profiling.profiling.js",
    "react-dom-profiling.development.js",
  ].map((f) => join(compiled, pkg, "cjs", f)),
);

const BUGGY = /(case 5:\s*resetHooksOnUnwind\((\w+)\);)(\s*default:)/;
const FIXED =
  /case 5:\s*resetHooksOnUnwind\((\w+)\);\s*\1 === hydrationParentFiber &&/;

const rewind = (fiber) =>
  `${fiber} === hydrationParentFiber && (isHydrating ? (popToNextHostParent(${fiber}), 5 === ${fiber}.tag && null != ${fiber}.stateNode && (nextHydratableInstance = ${fiber}.stateNode)) : (popToNextHostParent(${fiber}), (isHydrating = !0)));`;

let failed = false;
let handled = 0;
for (const file of FILES) {
  if (!existsSync(file)) continue;
  const src = readFileSync(file, "utf8");
  let state = "unknown";
  if (FIXED.test(src)) state = "already patched";
  else if (BUGGY.test(src)) {
    replaceFile(
      file,
      src.replace(
        BUGGY,
        (_m, head, fiber, tail) => `${head} ${rewind(fiber)}${tail}`,
      ),
    );
    state = "patched";
  }
  console.log(`patch-react-dom-replay: ${state} ${relative(compiled, file)}`);
  if (state === "unknown") failed = true;
  else handled += 1;
}
if (handled === 0) {
  console.error(`patch-react-dom-replay: nothing to patch in ${compiled}`);
  process.exit(1);
}
if (failed) {
  console.error(
    "patch-react-dom-replay: replayBeginWork changed; re-check whether the vendored react-dom still needs this patch.",
  );
  process.exit(1);
}
