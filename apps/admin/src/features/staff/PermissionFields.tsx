"use client";

import {
  AREA_LABELS,
  type StaffPermission,
  togglePermission,
} from "@/domain/staffPermissions";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Checkbox } from "@fe-platform/ui/adapters/Checkbox";
import { Modal } from "@fe-platform/ui/adapters/Modal";
import { useState } from "react";

export function PermissionFields({
  permissions,
  selected,
  onChange,
}: {
  permissions: readonly StaffPermission[];
  selected: readonly string[];
  onChange: (next: string[]) => void;
}) {
  const [confirming, setConfirming] = useState<StaffPermission | null>(null);
  const grantable = permissions.filter((p) => !p.ownerOnly);
  const areas = [...new Set(grantable.map((p) => p.area))];

  const set = (permission: string, on: boolean) =>
    onChange(togglePermission(selected, permission, on, permissions));

  return (
    <>
      {areas.map((area) => (
        <fieldset key={area} className="flex flex-col gap-2">
          <legend className="text-sm font-medium">
            {AREA_LABELS[area] ?? area}
          </legend>
          {grantable
            .filter((p) => p.area === area)
            .map((p) => (
              <Checkbox
                key={p.name}
                label={p.sensitive ? `${p.label} (nhạy cảm)` : p.label}
                checked={selected.includes(p.name)}
                onCheckedChange={(on) => {
                  if (on && p.sensitive) setConfirming(p);
                  else set(p.name, on);
                }}
              />
            ))}
        </fieldset>
      ))}
      <Modal
        isOpen={confirming !== null}
        onClose={() => setConfirming(null)}
        title="Cấp quyền nhạy cảm?"
        description={confirming?.label}
        footer={
          <>
            <Button
              type="button"
              variant="secondary"
              onClick={() => setConfirming(null)}
            >
              Hủy
            </Button>
            <Button
              type="button"
              onClick={() => {
                if (confirming) set(confirming.name, true);
                setConfirming(null);
              }}
            >
              Cấp quyền
            </Button>
          </>
        }
      >
        <p>Người trong nhóm sẽ làm được việc ảnh hưởng tới tiền hoặc hồ sơ.</p>
      </Modal>
    </>
  );
}
