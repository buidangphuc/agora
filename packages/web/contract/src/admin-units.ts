export interface AdminUnit {
  code: string;
  name: string;
  type: string;
}

export type Region = "north" | "central" | "south";

export interface AdminProvince extends AdminUnit {
  region: Region;
  wards: AdminUnit[];
}

export interface LegacyWard {
  name: string;
  to: string[];
}

export interface LegacyDistrict {
  name: string;
  wards: LegacyWard[];
}

export interface LegacyProvince {
  name: string;
  districts: LegacyDistrict[];
}

export async function loadAdminUnits(): Promise<AdminProvince[]> {
  const data = await import("../../../../contracts/admin-units/units.json");
  return data.default.provinces as AdminProvince[];
}

export async function loadLegacyUnits(): Promise<LegacyProvince[]> {
  const data = await import("../../../../contracts/admin-units/legacy.json");
  return data.default.provinces;
}

export const unitName = (unit: AdminUnit) => `${unit.type} ${unit.name}`;

export function findWard(
  provinces: AdminProvince[],
  code: string,
): { province: AdminProvince; ward: AdminUnit } | undefined {
  for (const province of provinces) {
    const ward = province.wards.find((w) => w.code === code);
    if (ward) return { province, ward };
  }
  return undefined;
}

export function plainText(text: string): string {
  return text
    .normalize("NFD")
    .replace(/\p{M}/gu, "")
    .replace(/đ/gi, "d")
    .toLowerCase()
    .replace(/\s+/g, " ")
    .trim();
}
