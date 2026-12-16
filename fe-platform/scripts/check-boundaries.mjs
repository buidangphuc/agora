import { relative } from "node:path";
import { isMain, read, root, sourceFiles } from "./lib.mjs";

const DECLARATION =
  /(?<!["'\w$.])(?:import|export)\b(?!\s*\()([\w\s{},*$]*?)\bfrom\s*["']([^"']+)["']|(?<!["'\w$.])import\s*\(?\s*["']([^"']+)["']/g;

function isTypeOnly(clause) {
  const c = clause.trim();
  if (/^type\b(?!\s*(?:,|$))/.test(c)) return true;
  const named = /^\{([^}]*)\}$/.exec(c);
  if (!named) return false;
  const parts = named[1]
    .split(",")
    .map((x) => x.trim())
    .filter(Boolean);
  return parts.length > 0 && parts.every((x) => /^type\s/.test(x));
}

export function stripComments(source) {
  let out = "";
  let i = 0;
  let quote = "";
  while (i < source.length) {
    const ch = source[i];
    const next = source[i + 1];
    if (quote) {
      out += ch;
      if (ch === "\\") {
        out += next ?? "";
        i += 2;
        continue;
      }
      if (ch === quote || (ch === "\n" && quote !== "`")) quote = "";
      i += 1;
    } else if (ch === '"' || ch === "'" || ch === "`") {
      quote = ch;
      out += ch;
      i += 1;
    } else if (ch === "/" && next === "/") {
      while (i < source.length && source[i] !== "\n") i += 1;
    } else if (ch === "/" && next === "*") {
      const end = source.indexOf("*/", i + 2);
      const stop = end < 0 ? source.length : end + 2;
      out += source.slice(i, stop).replace(/[^\n]/g, " ");
      i = stop;
    } else {
      out += ch;
      i += 1;
    }
  }
  return out;
}

export function importsOf(source) {
  const out = [];
  const text = stripComments(source);
  for (const m of text.matchAll(DECLARATION)) {
    out.push({
      spec: m[2] ?? m[3],
      line: text.slice(0, m.index + m[0].length).split("\n").length,
      typeOnly: m[2] !== undefined && isTypeOnly(m[1]),
    });
  }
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
  for (const { spec, line, typeOnly } of importsOf(text)) {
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
