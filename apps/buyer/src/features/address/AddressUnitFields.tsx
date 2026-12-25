"use client";

import {
  type AdminProvince,
  type LegacyProvince,
  findWard,
  loadAdminUnits,
  loadLegacyUnits,
  unitName,
} from "@fe-platform/contract/admin-units";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { RadioGroup } from "@fe-platform/ui/adapters/Radio";
import { Tabs } from "@fe-platform/ui/adapters/Tabs";
import { type ReactNode, useCallback, useEffect, useState } from "react";

import { UnitCombobox, type UnitOption } from "./UnitCombobox";

export interface AddressUnits {
  province: number;
  wardCode: string;
}

export interface AddressUnitErrors {
  province?: string;
  wardCode?: string;
}

const NO_UNITS: AddressUnits = { province: 0, wardCode: "" };
const NO_OLD_UNITS = { province: "", district: "", ward: "" };

type OldUnits = typeof NO_OLD_UNITS;

function useUnits<T>(load: () => Promise<T>, wanted: boolean) {
  const [data, setData] = useState<T>();
  const [failed, setFailed] = useState(false);
  const start = useCallback(() => {
    setFailed(false);
    load().then(setData, () => setFailed(true));
  }, [load]);
  useEffect(() => {
    if (wanted) start();
  }, [wanted, start]);
  return { data, failed, retry: start };
}

const byIndex = (units: { name: string }[] = []): UnitOption[] =>
  units.map((u, i) => ({
    value: String(i),
    label: u.name || "Cả huyện (không chia xã)",
  }));

const Field = ({ of, children }: { of: string; children: ReactNode }) => (
  <div data-address-field={of}>{children}</div>
);

export function AddressUnitFields({
  value,
  onChange,
  errors,
}: {
  value: AddressUnits;
  onChange: (value: AddressUnits) => void;
  errors: AddressUnitErrors;
}) {
  const [tab, setTab] = useState("current");
  const [old, setOld] = useState(NO_OLD_UNITS);
  const current = useUnits(loadAdminUnits, true);
  const legacy = useUnits(loadLegacyUnits, tab === "old");
  const failed = [current, legacy].filter((u) => u.failed);

  return (
    <div>
      <input type="hidden" name="province" value={value.province || ""} />
      <input type="hidden" name="wardCode" value={value.wardCode} />
      <Tabs
        activeId={tab}
        onChange={setTab}
        items={[
          {
            id: "current",
            label: "Địa chỉ hiện nay",
            content: tab === "current" && (
              <CurrentUnits
                units={current.data}
                value={value}
                onChange={onChange}
                errors={errors}
              />
            ),
          },
          {
            id: "old",
            label: "Địa chỉ cũ",
            content: tab === "old" && (
              <OldUnitFields
                units={current.data}
                legacy={current.data && legacy.data}
                old={old}
                onOldChange={setOld}
                value={value}
                onChange={onChange}
                errors={errors}
              />
            ),
          },
        ]}
      />
      {failed.length > 0 && (
        <div className="mt-3 space-y-2">
          <Alert
            type="error"
            description="Không tải được danh sách tỉnh thành."
          />
          <Button
            variant="outline"
            onClick={() => {
              for (const u of failed) u.retry();
            }}
          >
            Thử lại
          </Button>
        </div>
      )}
    </div>
  );
}

function CurrentUnits({
  units,
  value,
  onChange,
  errors,
}: {
  units?: AdminProvince[];
  value: AddressUnits;
  onChange: (value: AddressUnits) => void;
  errors: AddressUnitErrors;
}) {
  const province = units?.find((p) => Number(p.code) === value.province);
  return (
    <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
      <Field of="province">
        <UnitCombobox
          label="Tỉnh / Thành phố"
          placeholder={units ? "Tìm tỉnh / thành phố" : "Đang tải..."}
          disabled={!units}
          options={(units ?? []).map((p) => ({ value: p.code, label: p.name }))}
          value={province?.code ?? ""}
          onChange={(code) =>
            onChange({ province: Number(code), wardCode: "" })
          }
          error={errors.province}
        />
      </Field>
      <Field of="wardCode">
        <UnitCombobox
          label="Phường / Xã"
          placeholder={
            province ? "Tìm phường / xã" : "Chọn tỉnh / thành phố trước"
          }
          disabled={!province}
          options={(province?.wards ?? []).map((w) => ({
            value: w.code,
            label: unitName(w),
          }))}
          value={value.wardCode}
          onChange={(wardCode) => onChange({ ...value, wardCode })}
          error={errors.wardCode}
        />
      </Field>
    </div>
  );
}

function OldUnitFields({
  units = [],
  legacy,
  old,
  onOldChange,
  value,
  onChange,
  errors,
}: {
  units?: AdminProvince[];
  legacy?: LegacyProvince[];
  old: OldUnits;
  onOldChange: (old: OldUnits) => void;
  value: AddressUnits;
  onChange: (value: AddressUnits) => void;
  errors: AddressUnitErrors;
}) {
  const province = legacy?.[Number(old.province || Number.NaN)];
  const district = province?.districts[Number(old.district || Number.NaN)];
  const successors = district?.wards[Number(old.ward || Number.NaN)]?.to ?? [];

  function take(wardCode: string) {
    const found = findWard(units, wardCode);
    onChange(
      found ? { province: Number(found.province.code), wardCode } : NO_UNITS,
    );
  }

  function change(next: OldUnits, to: string[] = []) {
    onOldChange(next);
    if (to.length === 1) take(to[0]);
    else onChange(NO_UNITS);
  }

  const nameOf = (wardCode: string) => {
    const found = findWard(units, wardCode);
    return found ? `${unitName(found.ward)}, ${found.province.name}` : wardCode;
  };

  const missing = value.wardCode ? "" : "province wardCode";
  const error = value.wardCode ? undefined : errors.province || errors.wardCode;
  const next = !province ? "province" : !district ? "district" : "ward";
  const several = successors.length > 1;
  const at = (field: keyof OldUnits) =>
    next === field && !several ? missing : "";
  const errorAt = (field: keyof OldUnits, text: string) =>
    error && next === field && !old[field] ? text : undefined;

  return (
    <div className="space-y-4">
      <p className="text-sm text-text-secondary">
        Chọn địa chỉ trước ngày 01/07/2025, chúng tôi tìm phường / xã hiện nay
        giúp bạn.
      </p>
      <div className="grid grid-cols-1 gap-4 sm:grid-cols-3">
        <Field of={at("province")}>
          <UnitCombobox
            label="Tỉnh / Thành phố cũ"
            placeholder={legacy ? "Tìm tỉnh / thành phố" : "Đang tải..."}
            disabled={!legacy}
            options={byIndex(legacy)}
            value={old.province}
            onChange={(p) => change({ ...NO_OLD_UNITS, province: p })}
            error={errorAt("province", "Vui lòng chọn tỉnh / thành phố cũ.")}
          />
        </Field>
        <Field of={at("district")}>
          <UnitCombobox
            label="Quận / Huyện cũ"
            placeholder="Tìm quận / huyện"
            disabled={!province}
            options={byIndex(province?.districts)}
            value={old.district}
            onChange={(d) => change({ ...old, district: d, ward: "" })}
            error={errorAt("district", "Vui lòng chọn quận / huyện cũ.")}
          />
        </Field>
        <Field of={at("ward")}>
          <UnitCombobox
            label="Phường / Xã cũ"
            placeholder="Tìm phường / xã"
            disabled={!district}
            options={byIndex(district?.wards)}
            value={old.ward}
            onChange={(w) =>
              change({ ...old, ward: w }, district?.wards[Number(w)]?.to)
            }
            error={errorAt("ward", "Vui lòng chọn phường / xã cũ.")}
          />
        </Field>
      </div>
      {several && (
        <Field of={missing}>
          <RadioGroup
            legend="Nơi này nay thuộc nhiều phường / xã. Bạn ở đâu?"
            options={successors.map((c) => ({ value: c, label: nameOf(c) }))}
            value={value.wardCode}
            onChange={take}
          />
          {error && (
            <p role="alert" className="mt-1.5 text-xs font-medium text-danger">
              Vui lòng chọn phường / xã hiện nay.
            </p>
          )}
        </Field>
      )}
      <output className="block text-sm text-text-primary">
        {value.wardCode && units.length > 0 && (
          <>
            Địa chỉ hiện nay: <strong>{nameOf(value.wardCode)}</strong>
          </>
        )}
      </output>
    </div>
  );
}
