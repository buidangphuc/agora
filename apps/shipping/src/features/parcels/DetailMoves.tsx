"use client";

import { Button } from "@fe-platform/ui/adapters/Button";
import { useState } from "react";

import { MoveDialog } from "./MoveDialog";
import type { ParcelRow } from "./domain/rows";
import { moveText } from "./domain/words";

export function DetailMoves({ parcel }: { parcel?: ParcelRow }) {
  const [dialog, setDialog] = useState<{ to: number; parcel: ParcelRow }>();
  return (
    <div className="flex flex-wrap gap-2">
      {parcel?.allowedMoves.map((to) => (
        <Button
          key={to}
          variant="secondary"
          onClick={() => setDialog({ to, parcel })}
        >
          {moveText(to, parcel.state)}
        </Button>
      ))}
      {dialog ? (
        <MoveDialog
          to={dialog.to}
          from={dialog.parcel.state}
          parcels={[dialog.parcel]}
          onClose={() => setDialog(undefined)}
        />
      ) : null}
    </div>
  );
}
