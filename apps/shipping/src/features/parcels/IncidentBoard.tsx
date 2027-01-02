"use client";

import { Button } from "@fe-platform/ui/adapters/Button";
import { useState } from "react";

import { MoveDialog } from "./MoveDialog";
import { ParcelTable } from "./ParcelTable";
import { Problem } from "./Problem";
import { RETRY_AND_RETURN } from "./domain/moves";
import type { ParcelRow } from "./domain/rows";
import { moveText } from "./domain/words";

export function IncidentBoard({
  rows,
  canEdit,
  problem,
}: {
  rows: ParcelRow[];
  canEdit: boolean;
  problem?: string;
}) {
  const [dialog, setDialog] = useState<{ to: number; parcel: ParcelRow }>();
  return (
    <>
      {problem ? (
        <Problem kind={problem} />
      ) : (
        <ParcelTable
          caption="Giao không thành công"
          listPath="/incidents"
          rows={rows}
          trailing={
            canEdit
              ? [
                  {
                    key: "moves",
                    title: "Xử lý",
                    action: true,
                    render: (row) => (
                      <div className="flex flex-wrap gap-2">
                        {row.allowedMoves
                          .filter((to) => RETRY_AND_RETURN.includes(to))
                          .map((to) => (
                            <Button
                              key={to}
                              size="sm"
                              variant="secondary"
                              onClick={() => setDialog({ to, parcel: row })}
                            >
                              {moveText(to, row.state)}
                            </Button>
                          ))}
                      </div>
                    ),
                  },
                ]
              : []
          }
        />
      )}
      {dialog ? (
        <MoveDialog
          to={dialog.to}
          from={dialog.parcel.state}
          parcels={[dialog.parcel]}
          onClose={() => setDialog(undefined)}
        />
      ) : null}
    </>
  );
}
