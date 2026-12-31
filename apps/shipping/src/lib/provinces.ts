import "server-only";

import { loadAdminUnits } from "@fe-platform/contract/admin-units";

import type { ProvinceOption } from "@/features/parcels/domain/rows";

export async function loadProvinces(): Promise<ProvinceOption[]> {
  const units = await loadAdminUnits().catch(() => []);
  return units.map((unit) => ({ code: Number(unit.code), name: unit.name }));
}
