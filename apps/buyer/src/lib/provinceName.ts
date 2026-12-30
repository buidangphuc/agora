import "server-only";

import { loadAdminUnits } from "@fe-platform/contract/admin-units";

export async function provinceName(code: number): Promise<string | undefined> {
  if (!code) return undefined;
  const units = await loadAdminUnits().catch(() => []);
  return units.find((p) => Number(p.code) === code)?.name;
}
