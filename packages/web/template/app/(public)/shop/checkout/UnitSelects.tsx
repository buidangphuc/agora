"use client";

import {
  type AdminProvince,
  loadAdminUnits,
  unitName,
} from "@fe-platform/contract/admin-units";
import { NativeSelect } from "@fe-platform/ui";
import { useEffect, useState } from "react";

export function UnitSelects() {
  const [provinces, setProvinces] = useState<AdminProvince[]>([]);
  const [code, setCode] = useState("");

  useEffect(() => {
    void loadAdminUnits().then(setProvinces, () => setProvinces([]));
  }, []);

  const wards = provinces.find((p) => p.code === code)?.wards ?? [];
  return (
    <>
      <NativeSelect
        label="Province"
        name="province"
        required
        value={code}
        onChange={(e) => setCode(e.target.value)}
        options={[
          { value: "", label: "Choose a province" },
          ...provinces.map((p) => ({ value: p.code, label: p.name })),
        ]}
      />
      <NativeSelect
        key={code}
        label="Ward"
        name="wardCode"
        required
        defaultValue=""
        options={[
          { value: "", label: "Choose a ward" },
          ...wards.map((w) => ({ value: w.code, label: unitName(w) })),
        ]}
      />
    </>
  );
}
