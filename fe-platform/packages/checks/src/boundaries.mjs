import { relative } from "node:path";
import { read } from "./walk.mjs";

const IMPORT = /(?<!["'])(?:\bfrom|\bimport)\s*\(?\s*["']([^"']+)["']/g;
const TYPE_IMPORT =
  /\b(?:import|export)\s+type\b[^;]*?\bfrom\s*["'][^"']+["']/g;

const VIEW_ALLOWED = [
  /^react$/,
  /^next\/(?:link|image)$/,
  /^@fe-platform\/(?:ui|tokens)(?:\/|$)/,
  /(?:^|\/)domain(?:\/|$)/,
  /(?:^|\/)components\//,
  /^@\/features\/[^/]+\/[A-Z][^/]*$/,
  /^\.{1,2}\/(?:[^/]+\/)*[A-Z][^/]*$/,
];

const VIEW_DENIED_BASENAME = /^(?:actions|.*Actions|use[A-Z].*)$/;
const VIEW_DENIED_ROOT = /(?:^@\/|\/)(?:lib|generated)\//;

const ASYNC_FLAG =
  /^(?:is)?(?:pending|loading|submitting|saving|sending|uploading|busy|searching|applying|removing|adding|fetching)$/i;
const BOOLEAN_STATE =
  /const\s*\[\s*(\w+)\s*,[^\]]*\]\s*=\s*useState(?:<boolean>\s*\(\s*(?:true|false)?\s*\)|\(\s*(?:true|false)\s*\))/g;

export function viewAllows(spec) {
  const base = (spec.split("/").pop() ?? "").replace(/\.[cm]?[jt]sx?$/, "");
  if (VIEW_DENIED_BASENAME.test(base) || VIEW_DENIED_ROOT.test(spec))
    return false;
  return VIEW_ALLOWED.some((re) => re.test(spec));
}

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
      if (isView && !typeOnly.has(i + 1) && !viewAllows(spec)) {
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

export function scanState(file, text) {
  if (/\.test\.[cm]?[jt]sx?$/.test(file)) return [];
  const out = [];
  for (const m of text.matchAll(BOOLEAN_STATE)) {
    if (!ASYNC_FLAG.test(m[1])) continue;
    out.push({
      line: text.slice(0, m.index).split("\n").length,
      rule: "async-boolean-state",
      spec: m[1],
    });
  }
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
