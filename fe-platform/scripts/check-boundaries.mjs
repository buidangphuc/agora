import { scanTree } from "@fe-platform/checks";
import { isMain, root, sourceFiles } from "./lib.mjs";

export { scanImports, scanState } from "@fe-platform/checks";

if (isMain(import.meta.url)) {
  const violations = scanTree(sourceFiles(), root);
  for (const v of violations)
    console.log(`${v.file}:${v.line}  ${v.rule}  ${v.spec}`);
  console.log(`\nboundary check: ${violations.length} violation(s)`);
  process.exit(violations.length > 0 ? 1 : 0);
}
