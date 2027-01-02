"use client";

import { Button } from "@fe-platform/ui/adapters/Button";
import { Checkbox } from "@fe-platform/ui/adapters/Checkbox";
import { useState } from "react";

import { MoveDialog } from "./MoveDialog";
import { ParcelTable } from "./ParcelTable";
import { Problem } from "./Problem";
import { type ParcelFilters, listHref } from "./domain/filters";
import { MAX_MOVES, commonMoves, commonState } from "./domain/moves";
import type { ParcelRow } from "./domain/rows";
import { moveText } from "./domain/words";

export function ParcelBoard({
  rows,
  canEdit,
  problem,
  filters,
  listPath,
}: {
  rows: ParcelRow[];
  canEdit: boolean;
  problem?: string;
  filters: ParcelFilters;
  listPath: string;
}) {
  const [codes, setCodes] = useState<string[]>([]);
  const [dialog, setDialog] = useState<{
    to: number;
    from?: number;
    parcels: ParcelRow[];
  }>();
  const selected = rows.filter((row) => codes.includes(row.code));
  const moves = commonMoves(selected);
  const from = commonState(selected);

  function toggle(code: string, checked: boolean) {
    setCodes((current) =>
      checked ? [...current, code] : current.filter((value) => value !== code),
    );
  }

  return (
    <div className="space-y-3">
      {canEdit && selected.length > 0 ? (
        <div className="flex flex-wrap items-center gap-2">
          <span className="text-sm text-text-secondary">
            Đã chọn {selected.length} kiện
          </span>
          {moves.length === 0 ? (
            <span className="text-sm text-text-secondary">
              Không có bước chuyển chung
            </span>
          ) : null}
          {moves.map((to) => (
            <Button
              key={to}
              size="sm"
              variant="secondary"
              onClick={() => setDialog({ to, from, parcels: selected })}
            >
              {moveText(to, from)}
            </Button>
          ))}
        </div>
      ) : null}
      {problem ? (
        <Problem kind={problem} />
      ) : (
        <ParcelTable
          caption="Danh sách kiện"
          rows={rows}
          listPath={listPath}
          shopHref={(shopId) => listHref(filters, { shopId, pageToken: "" })}
          leading={
            canEdit
              ? [
                  {
                    key: "select",
                    title: "Chọn",
                    render: (row) => (
                      <Checkbox
                        label={`Chọn ${row.code}`}
                        labelHidden
                        checked={codes.includes(row.code)}
                        disabled={
                          !codes.includes(row.code) &&
                          selected.length >= MAX_MOVES
                        }
                        onCheckedChange={(checked) => toggle(row.code, checked)}
                      />
                    ),
                  },
                ]
              : []
          }
        />
      )}
      {dialog ? (
        <MoveDialog
          bulk
          to={dialog.to}
          from={dialog.from}
          parcels={dialog.parcels}
          onClose={() => {
            setDialog(undefined);
            setCodes([]);
          }}
        />
      ) : null}
    </div>
  );
}
