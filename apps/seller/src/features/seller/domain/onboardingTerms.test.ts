// @vitest-environment node
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

import { describe, expect, it } from "vitest";

import { SELLER_TERMS_VERSION } from "./onboardingTerms";

const REPO = new URL("../../../../../../", import.meta.url);

function firstMatch(path: string, pattern: RegExp): string | undefined {
  const text = readFileSync(fileURLToPath(new URL(path, REPO)), "utf8");
  return text.match(pattern)?.[1];
}

describe("seller terms version", () => {
  it("the constant equals the version of compose, GitOps and the legal page", () => {
    const identity = /^\s*SELLER_TERMS_VERSIONS: "([^",]+)/m;
    expect({
      compose: firstMatch("infra/compose/services.yaml", identity),
      gitops: firstMatch("infra/gitops/services/identity.yaml", identity),
      page: firstMatch(
        "apps/buyer/content/legal/dieu-khoan-nguoi-ban.md",
        /^version: (.+)$/m,
      ),
    }).toEqual({
      compose: SELLER_TERMS_VERSION,
      gitops: SELLER_TERMS_VERSION,
      page: SELLER_TERMS_VERSION,
    });
  });
});
