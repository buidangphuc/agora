import { relative } from "node:path";
import ts from "typescript";
import { isMain, read, root, sourceFiles } from "./lib.mjs";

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
  /^next\/(?:link|image)$/,
  /^@fe-platform\/(?:ui|tokens)(?:\/|$)/,
  /(?:^|\/)domain(?:\/|$)/,
  /(?:^|\/)components\//,
  /View$/,
];

const DOMAIN_FORBIDDEN = [
  /^react(?:-dom)?(?:\/|$)/,
  /^next(?:\/|$)/,
  /^@fe-platform\/(?:ui|session)(?:\/|$)/,
  /^server-only$/,
  /(?:^|\/)(?:lib|app|components)(?:\/|$)/,
];

export function scanImports(file, text) {
  const out = [];
  const path = file.replaceAll("\\", "/");
  const inPublic = path.includes("/(public)/");
  const inPackage = /(^|\/)packages\//.test(path);
  const inTemplate = /(^|\/)templates\//.test(path);
  const isClient = /^\s*["']use client["']/.test(text);
  const isTest = /\.test\.[cm]?[jt]sx?$/.test(path);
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
      (/(^|\/)templates\//.test(spec) || spec.startsWith("@fe-platform/app"))
    ) {
      out.push({ line, rule: "package-imports-app", spec });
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
      (spec === "@fe-platform/api-client" ||
        spec === "server-only" ||
        /(^|\/)lib\/session$/.test(spec))
    ) {
      out.push({ line, rule: "client-imports-server-only", spec });
    }
    if (isView && !typeOnly && !VIEW_ALLOWED.some((re) => re.test(spec))) {
      out.push({ line, rule: "view-imports-data", spec });
    }
    if (isDomain && !typeOnly && DOMAIN_FORBIDDEN.some((re) => re.test(spec))) {
      out.push({ line, rule: "domain-imports-framework", spec });
    }
  }
  return out;
}

export function scanTree(files) {
  const found = [];
  for (const file of files) {
    for (const v of scanImports(file, read(file))) {
      found.push({ file: relative(root, file), ...v });
    }
  }
  return found;
}

if (isMain(import.meta.url)) {
  const violations = scanTree(sourceFiles());
  for (const v of violations)
    console.log(`${v.file}:${v.line}  ${v.rule}  ${v.spec}`);
  console.log(`\nboundary check: ${violations.length} violation(s)`);
  process.exit(violations.length > 0 ? 1 : 0);
}
