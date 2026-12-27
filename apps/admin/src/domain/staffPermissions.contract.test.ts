import { readFileSync } from "node:fs";
import { join } from "node:path";

import { describe, expect, it } from "vitest";

import { STAFF_PERMISSIONS } from "./staffPermissions";

const shared: {
  permissions: {
    name: string;
    area: string;
    sensitive: boolean;
    owner_only: boolean;
    view: string;
  }[];
} = JSON.parse(
  readFileSync(
    join(__dirname, "../../../../contracts/testdata/staff-permissions.json"),
    "utf8",
  ),
);

describe("the staff permissions of the admin app", () => {
  it("names exactly the permissions of the contract", () => {
    expect(
      STAFF_PERMISSIONS.map(({ label, ...p }) => p).sort((a, b) =>
        a.name.localeCompare(b.name),
      ),
    ).toEqual(
      shared.permissions.map((p) => ({
        name: p.name,
        area: p.area,
        sensitive: p.sensitive,
        ownerOnly: p.owner_only,
        view: p.view,
      })),
    );
  });

  it("has one Vietnamese label for each name", () => {
    const labels = STAFF_PERMISSIONS.map((p) => p.label);
    expect(new Set(labels).size).toBe(labels.length);
    for (const p of STAFF_PERMISSIONS) expect(p.label).not.toBe(p.name);
  });
});
