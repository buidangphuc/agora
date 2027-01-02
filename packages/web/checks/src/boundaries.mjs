import { builtinModules } from "node:module";
import { posix, relative } from "node:path";
import ts from "typescript";
import { read } from "./walk.mjs";

function scriptKind(file) {
  if (/\.[cm]?jsx$|\.tsx$/.test(file)) return ts.ScriptKind.TSX;
  if (/\.[cm]?js$/.test(file)) return ts.ScriptKind.JS;
  return ts.ScriptKind.TS;
}

function allTypeOnly(elements) {
  return elements.length > 0 && elements.every((el) => el.isTypeOnly);
}

export function importsOf(source, file = "module.tsx") {
  const sf = ts.createSourceFile(
    file,
    source,
    ts.ScriptTarget.Latest,
    false,
    scriptKind(file),
  );
  const out = [];
  const add = (node, typeOnly) => {
    out.push({
      spec: node.text,
      line: sf.getLineAndCharacterOfPosition(node.getStart(sf)).line + 1,
      typeOnly,
    });
  };
  const visit = (node) => {
    if (
      ts.isImportDeclaration(node) &&
      ts.isStringLiteral(node.moduleSpecifier)
    ) {
      const clause = node.importClause;
      const named = clause?.namedBindings;
      add(
        node.moduleSpecifier,
        Boolean(
          clause?.isTypeOnly ||
            (clause &&
              !clause.name &&
              named &&
              ts.isNamedImports(named) &&
              allTypeOnly(named.elements)),
        ),
      );
    } else if (
      ts.isExportDeclaration(node) &&
      node.moduleSpecifier &&
      ts.isStringLiteral(node.moduleSpecifier)
    ) {
      const clause = node.exportClause;
      add(
        node.moduleSpecifier,
        Boolean(
          node.isTypeOnly ||
            (clause &&
              ts.isNamedExports(clause) &&
              allTypeOnly(clause.elements)),
        ),
      );
    } else if (
      ts.isCallExpression(node) &&
      node.expression.kind === ts.SyntaxKind.ImportKeyword &&
      node.arguments[0] &&
      ts.isStringLiteralLike(node.arguments[0])
    ) {
      add(node.arguments[0], false);
    }
    ts.forEachChild(node, visit);
  };
  visit(sf);
  return out;
}

const VIEW_ALLOWED = [
  /^react$/,
  /^@fe-platform\/contract\/views\/access$/,
  /^next\/(?:link|image)$/,
  /^@fe-platform\/(?:ui|tokens)(?:\/|$)/,
  /(?:^|\/)domain(?:\/|$)/,
  /(?:^|\/)components\//,
  /^@\/features\/[^/]+\/[A-Z][^/]*$/,
  /^\.{1,2}\/(?:[^/]+\/)*[A-Z][^/]*$/,
];

const VIEW_DENIED_BASENAME = /^(?:actions|.*Actions|use[A-Z].*)$/;
const VIEW_DENIED_ROOT = /(?:^@\/|\/)(?:lib|generated)(?:\/|$)/;

const ASYNC_FLAG =
  /^(?:is)?(?:pending|loading|submitting|saving|sending|uploading|busy|searching|applying|removing|adding|fetching)$/i;
export function viewAllows(spec) {
  const base = (spec.split("/").pop() ?? "").replace(/\.[cm]?[jt]sx?$/, "");
  if (VIEW_DENIED_BASENAME.test(base) || VIEW_DENIED_ROOT.test(spec))
    return false;
  return VIEW_ALLOWED.some((re) => re.test(spec));
}

const DOMAIN_FORBIDDEN = [
  /^react(?:-dom)?(?:\/|$)/,
  /^next(?:\/|$)/,
  /^@fe-platform\/(?!ui\/adapters\/cursorStack$)(?:ui|session|analytics)(?:\/|$)/,
  /^server-only$/,
  /(?:^|\/)(?:lib|app|components)(?:\/|$)/,
];

const CONTRACT_FORBIDDEN = [
  /^(?:react|react-dom|next)(?:\/|$)/,
  /^(?:server|client)-only$/,
  /^node:/,
  /^@connectrpc\/connect-(?:node|web)(?:\/|$)/,
  /^@fe-platform\//,
];

const CONTRACT_DATA = /^(?:\.\.\/){4}contracts\/(?:[\w-]+\/)*[\w-]+\.json$/;

function leavesContract(path, spec) {
  if (!/^\.{1,2}(?:\/|$)/.test(spec) || CONTRACT_DATA.test(spec)) return false;
  const inside = path.slice(
    path.lastIndexOf("packages/web/contract/") +
      "packages/web/contract/".length,
  );
  return /^\.\.(?:\/|$)/.test(posix.join(posix.dirname(inside), spec));
}

function contractForbids(path, spec) {
  return (
    leavesContract(path, spec) ||
    CONTRACT_FORBIDDEN.some((re) => re.test(spec)) ||
    builtinModules.includes(spec)
  );
}

export function scanImports(file, text) {
  const out = [];
  const path = file.replaceAll("\\", "/");
  const inPublic = path.includes("/(public)/");
  const inTemplate = /(^|\/)packages\/web\/template\//.test(path);
  const inPackage = !inTemplate && /(^|\/)packages\/web\//.test(path);
  const isClient = /^\s*["']use client["']/.test(text);
  const isTest = /\.test\.[cm]?[jt]sx?$/.test(path);
  const isContract = !isTest && /(?:^|\/)packages\/web\/contract\//.test(path);
  const isView = !isTest && /View\.tsx$/.test(path);
  const isDomain = !isTest && /(?:^|\/)domain\//.test(path);
  for (const { spec, line, typeOnly } of importsOf(text, path)) {
    if (
      inPublic &&
      (spec.includes("(internal)") || /(^|\/)internal(\/|$)/.test(spec))
    ) {
      out.push({ line, rule: "public-imports-internal", spec });
    }
    if (
      inPackage &&
      (/(^|\/)template\//.test(spec) || spec.startsWith("@fe-platform/app"))
    ) {
      out.push({ line, rule: "package-imports-app", spec });
    }
    if (isContract && contractForbids(path, spec)) {
      out.push({ line, rule: "contract-imports-platform", spec });
    }
    if (
      inTemplate &&
      (spec.includes("/generated/") ||
        spec.startsWith("@connectrpc/") ||
        spec.startsWith("@bufbuild/"))
    ) {
      out.push({ line, rule: "app-imports-transport", spec });
    }
    if (
      isClient &&
      (spec === "@fe-platform/gateway-server" ||
        spec === "@fe-platform/session/guest-guard" ||
        spec === "server-only" ||
        /(^|\/)lib\/session$/.test(spec))
    ) {
      out.push({ line, rule: "client-imports-server-only", spec });
    }
    if (isView && !typeOnly && !viewAllows(spec)) {
      out.push({ line, rule: "view-imports-data", spec });
    }
    if (isDomain && !typeOnly && DOMAIN_FORBIDDEN.some((re) => re.test(spec))) {
      out.push({ line, rule: "domain-imports-framework", spec });
    }
  }
  return out;
}

function isBooleanState(call) {
  const callee = call.expression;
  const name = ts.isIdentifier(callee)
    ? callee.text
    : ts.isPropertyAccessExpression(callee)
      ? callee.name.text
      : "";
  if (name !== "useState") return false;
  const typeArg = call.typeArguments?.[0];
  if (typeArg) return typeArg.kind === ts.SyntaxKind.BooleanKeyword;
  const arg = call.arguments[0];
  return (
    arg !== undefined &&
    (arg.kind === ts.SyntaxKind.TrueKeyword ||
      arg.kind === ts.SyntaxKind.FalseKeyword)
  );
}

export function scanState(file, text) {
  const path = file.replaceAll("\\", "/");
  if (/\.test\.[cm]?[jt]sx?$/.test(path)) return [];
  const sf = ts.createSourceFile(
    path,
    text,
    ts.ScriptTarget.Latest,
    false,
    scriptKind(path),
  );
  const out = [];
  const visit = (node) => {
    if (
      ts.isVariableDeclaration(node) &&
      ts.isArrayBindingPattern(node.name) &&
      node.initializer &&
      ts.isCallExpression(node.initializer) &&
      isBooleanState(node.initializer)
    ) {
      const first = node.name.elements[0];
      if (
        first &&
        ts.isBindingElement(first) &&
        ts.isIdentifier(first.name) &&
        ASYNC_FLAG.test(first.name.text)
      ) {
        out.push({
          line:
            sf.getLineAndCharacterOfPosition(first.name.getStart(sf)).line + 1,
          rule: "async-boolean-state",
          spec: first.name.text,
        });
      }
    }
    ts.forEachChild(node, visit);
  };
  visit(sf);
  return out;
}

export function scanFile(file, text) {
  return [...scanImports(file, text), ...scanState(file, text)].sort(
    (a, b) => a.line - b.line,
  );
}

export function scanTree(files, root) {
  const found = [];
  for (const file of files) {
    for (const v of scanFile(file, read(file))) {
      found.push({ file: root ? relative(root, file) : file, ...v });
    }
  }
  return found;
}
