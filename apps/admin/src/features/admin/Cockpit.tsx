"use client";

import { type ReactNode, useEffect, useState } from "react";

import type { EngineerTools } from "@/lib/engineerTools";

import {
  type CockpitData,
  type CockpitStatus,
  CockpitView,
} from "./CockpitView";

// Every figure on this page comes from the gateway's GET /api/admin/metrics
// (Prometheus telemetry, the analytics service order facts, Jaeger traces). The first
// payload is fetched server-side with the session token and passed in as
// `initial`; refreshes go through the same-origin route handler, which forwards
// the token (the browser never holds it). When a source has no data the widget
// says so — it never falls back to a placeholder number.

const METRICS_URL = "/api/admin/metrics";
const POLL_MS = 3000;

export function Cockpit({
  initial,
  linkListings,
  linkReports,
  linkUsers,
  linkDisputes,
  linkAudit,
  linkReferrals,
  tools,
  reports,
}: {
  initial: CockpitData | null;
  linkListings: boolean;
  linkReports: boolean;
  linkUsers: boolean;
  linkDisputes?: boolean;
  linkAudit?: boolean;
  linkReferrals?: boolean;
  tools?: EngineerTools;
  reports?: ReactNode;
}) {
  const [data, setData] = useState<CockpitData | null>(initial);
  const [status, setStatus] = useState<CockpitStatus>(
    initial !== null ? "ready" : "loading",
  );

  useEffect(() => {
    let cancelled = false;
    const fetchMetrics = async () => {
      try {
        const res = await fetch(METRICS_URL, { cache: "no-store" });
        if (res.status === 401 || res.status === 403) {
          if (cancelled) return;
          setData(null);
          setStatus("denied");
          return;
        }
        if (!res.ok) throw new Error(`status ${res.status}`);
        const json = (await res.json()) as CockpitData;
        if (cancelled) return;
        setData(json);
        setStatus("ready");
      } catch {
        if (cancelled) return;
        setData(null);
        setStatus((s) => (s === "denied" ? "denied" : "failed"));
      }
    };

    // The server already rendered `initial`; the first poll waits one interval.
    if (initial === null) fetchMetrics();
    const interval = setInterval(fetchMetrics, POLL_MS);
    return () => {
      cancelled = true;
      clearInterval(interval);
    };
  }, [initial]);

  return (
    <CockpitView
      data={data}
      status={status}
      pollMs={POLL_MS}
      linkListings={linkListings}
      linkReports={linkReports}
      linkUsers={linkUsers}
      linkDisputes={linkDisputes}
      linkAudit={linkAudit}
      linkReferrals={linkReferrals}
      tools={tools}
      reports={reports}
    />
  );
}
