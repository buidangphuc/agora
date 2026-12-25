import { readFileSync } from "node:fs";
import { join } from "node:path";

import { describe, expect, it } from "vitest";

import { AUDIT_ACTIONS, AUDIT_TARGET_TYPES } from "./auditCatalogue";

const shared: { actions: string[]; target_types: string[] } = JSON.parse(
  readFileSync(
    join(
      __dirname,
      "../../../../../../contracts/testdata/audit-catalogue.json",
    ),
    "utf8",
  ),
);

describe("the audit catalogue of the admin app", () => {
  it("offers exactly the actions and target types that audit accepts", () => {
    expect([...AUDIT_ACTIONS.keys()].sort()).toEqual(shared.actions);
    expect([...AUDIT_TARGET_TYPES.keys()].sort()).toEqual(shared.target_types);
  });

  it("has one Vietnamese label for each name", () => {
    for (const labels of [AUDIT_ACTIONS, AUDIT_TARGET_TYPES]) {
      expect(new Set(labels.values()).size).toBe(labels.size);
      for (const [name, label] of labels) expect(label).not.toBe(name);
    }
  });
});
