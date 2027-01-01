"use client";

import React, { useCallback, useEffect, useRef, useState } from "react";

import { Tabs } from "@fe-platform/ui/adapters/Tabs";
import { type OrderDetailTab, parseDetailTab } from "./domain/detailTab";

/**
 * Hành trình / Trả hàng tabs of the order detail. Both panels stay mounted so
 * the timeline fetch and the dialogs of the returns survive a tab switch; the active tab
 * is mirrored to `?tab=` with history.replaceState (no server round trip).
 */
export function OrderDetailTabs({
  initialTab,
  undoCount,
  timeline,
  returns,
}: {
  initialTab: OrderDetailTab;
  undoCount?: number;
  timeline: React.ReactNode;
  returns: React.ReactNode;
}) {
  const [active, setActive] = useState<OrderDetailTab>(initialTab);

  const change = useCallback((id: string) => {
    const next = parseDetailTab(id);
    setActive(next);
    const url = new URL(window.location.href);
    if (next === "timeline") url.searchParams.delete("tab");
    else url.searchParams.set("tab", next);
    window.history.replaceState(null, "", `${url.pathname}${url.search}`);
  }, []);

  // A return requested from the header Modal shows up in the returns panel: bring that
  // panel forward so the buyer sees it instead of an unchanged timeline.
  const before = useRef(undoCount);
  useEffect(() => {
    if (undoCount === undefined) return;
    if (before.current !== undefined && undoCount > before.current) {
      change("returns");
    }
    before.current = undoCount;
  }, [undoCount, change]);

  return (
    <Tabs
      activeId={active}
      onChange={change}
      items={[
        { id: "timeline", label: "Hành trình", content: timeline },
        { id: "returns", label: "Trả hàng / Hoàn tiền", content: returns },
      ]}
    />
  );
}
