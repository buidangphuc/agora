import { relative } from "node:path";
import { isMain, read, root, sourceFiles } from "./lib.mjs";

const IMPORT = /(?:\bfrom|\bimport)\s*\(?\s*["']([^"']+)["']/g;
const TYPE_IMPORT =
  /\b(?:import|export)\s+type\b[^;]*?\bfrom\s*["'][^"']+["']/g;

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
  /(?:^|\/)(?:lib|app|components)\//,
];

function typeOnlyLines(text) {
  const out = new Set();
  for (const m of text.matchAll(TYPE_IMPORT)) {
    out.add(text.slice(0, m.index + m[0].length).split("\n").length);
  }
  return out;
}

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
  const typeOnly = isView || isDomain ? typeOnlyLines(text) : new Set();
  const lines = text.split("\n");
  lines.forEach((line, i) => {
    for (const m of line.matchAll(IMPORT)) {
      const spec = m[1];
      if (
        inPublic &&
        (spec.includes("(internal)") || /(^|\/)internal(\/|$)/.test(spec))
      ) {
        out.push({ line: i + 1, rule: "public-imports-internal", spec });
      }
      if (
        inPackage &&
        (/(^|\/)templates\//.test(spec) || spec.startsWith("@fe-platform/app"))
      ) {
        out.push({ line: i + 1, rule: "package-imports-app", spec });
      }
      if (
        inTemplate &&
        (spec.includes("/generated/") ||
          spec.startsWith("@connectrpc/") ||
          spec.startsWith("@bufbuild/"))
      ) {
        out.push({ line: i + 1, rule: "app-imports-transport", spec });
      }
      if (
        isClient &&
        (spec === "@fe-platform/api-client" ||
          spec === "server-only" ||
          /(^|\/)lib\/session$/.test(spec))
      ) {
        out.push({ line: i + 1, rule: "client-imports-server-only", spec });
      }
      if (
        isView &&
        !typeOnly.has(i + 1) &&
        !VIEW_ALLOWED.some((re) => re.test(spec))
      ) {
        out.push({ line: i + 1, rule: "view-imports-data", spec });
      }
      if (
        isDomain &&
        !typeOnly.has(i + 1) &&
        DOMAIN_FORBIDDEN.some((re) => re.test(spec))
      ) {
        out.push({ line: i + 1, rule: "domain-imports-framework", spec });
      }
    }
  });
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
