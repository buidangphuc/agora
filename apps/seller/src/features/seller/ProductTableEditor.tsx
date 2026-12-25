"use client";

import { useState } from "react";

import type { ViewListing } from "@/lib/gateway/listings";
import { Button } from "@fe-platform/ui/adapters/Button";
import { QuickEditTable } from "./QuickEditTable";

/** Shows the filter and the server-rendered table, or the quick edit in their place. */
export function ProductTableEditor({
  items,
  filter,
  children,
}: {
  items: ViewListing[];
  filter: React.ReactNode;
  children: React.ReactNode;
}) {
  const [editing, setEditing] = useState(false);
  if (editing) {
    return <QuickEditTable items={items} onClose={() => setEditing(false)} />;
  }
  return (
    <>
      {filter}
      {items.length > 0 && (
        <div className="flex justify-end px-4 pt-4 sm:px-6">
          <Button variant="outline" size="sm" onClick={() => setEditing(true)}>
            Sửa nhanh
          </Button>
        </div>
      )}
      {children}
    </>
  );
}
