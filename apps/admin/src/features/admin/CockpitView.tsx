"use client";

import { formatMoney } from "@fe-platform/ui";
import React from "react";

import { formatVnClock } from "@/domain/dateTime";
import { Badge, type BadgeVariant } from "@fe-platform/ui/adapters/Badge";
import { Card, CardFooter, CardHeader } from "@fe-platform/ui/adapters/Card";
import { Link } from "@fe-platform/ui/adapters/Link";
import { Table } from "@fe-platform/ui/adapters/Table";

import {
  type TrackingQuality,
  TrackingQualityPanel,
} from "./TrackingQualityPanel";
import { serviceHealthText } from "./domain/codeLabels";

const JAEGER_URL = "http://localhost:16686";
const KAFKA_UI_URL = "http://localhost:8088";
const GRAFANA_URL = "http://localhost:3003";

const NO_DATA = "—";
const NO_DATA_TEXT = "Chưa có dữ liệu";

export interface ServiceHealth {
  name: string;
  port: number;
  status: string;
  rps: number;
  p95_latency_ms: number | null;
  p99_latency_ms: number | null;
  error_rate: number | null;
}

export interface TraceSummary {
  trace_id: string;
  operation: string;
  span_count: number;
  duration_ms: number;
  started_at: string;
  jaeger_url: string;
}

export interface RecentOrder {
  order_id: string;
  seller_id: string;
  /** Minor units (dong). */
  total: number;
  paid_at: string;
}

export interface CockpitData {
  timestamp: string;
  prometheus_available?: boolean;
  total_rps: number;
  avg_latency_ms: number | null;
  total_orders_24h: number | null;
  total_revenue_24h: number | null;
  services: ServiceHealth[] | null;
  recent_orders: RecentOrder[] | null;
  recent_traces: TraceSummary[] | null;
  /** Null when analytics cannot be reached (or an older gateway). */
  tracking_quality?: TrackingQuality | null;
}

function num(v: number | null | undefined, digits: number, unit = ""): string {
  if (typeof v !== "number" || !Number.isFinite(v)) return NO_DATA;
  return `${v.toFixed(digits)}${unit}`;
}

function count(v: number | null | undefined): string {
  if (typeof v !== "number" || !Number.isFinite(v)) return NO_DATA;
  // Fixed locale: the server render and the browser must format identically.
  return v.toLocaleString("en-US");
}

function revenue(v: number | null | undefined): string {
  return formatMoney(v as number) || NO_DATA;
}

const STATUS_TONE: Record<string, BadgeVariant> = {
  HEALTHY: "success",
  DEGRADED: "danger",
  IDLE: "primary",
  NO_DATA: "neutral",
  UNKNOWN: "neutral",
};

/** HH:MM:SS in Vietnam time of an RFC 3339 timestamp, or a dash if it does not parse. */
function clock(ts: string | undefined): string {
  const at = ts ? formatVnClock(ts) : null;
  return at ? `${at} (UTC+7)` : NO_DATA;
}

export type CockpitStatus = "loading" | "ready" | "failed" | "denied";

export function CockpitView({
  data,
  status,
  pollMs,
  linkListings,
  linkReports,
  linkUsers,
  linkDisputes,
  linkAudit,
  linkReferrals,
}: {
  data: CockpitData | null;
  status: CockpitStatus;
  pollMs: number;
  linkListings: boolean;
  linkReports: boolean;
  linkUsers: boolean;
  linkDisputes?: boolean;
  linkAudit?: boolean;
  linkReferrals?: boolean;
}) {
  const loaded = status !== "loading";
  const promUp = data?.prometheus_available !== false && data !== null;
  const services = data?.services ?? [];
  const traces = data?.recent_traces ?? [];
  const orders = data?.recent_orders ?? [];

  const banner =
    status === "denied"
      ? "Phiên đăng nhập hết hạn hoặc tài khoản không có quyền."
      : status === "failed"
        ? "Không kết nối được gateway — chưa có số liệu."
        : loaded && data && data.prometheus_available === false
          ? "Prometheus không khả dụng — chưa có số liệu telemetry."
          : null;

  return (
    <div className="space-y-6 md:space-y-8">
      <div className="flex flex-col gap-4 lg:flex-row lg:items-end lg:justify-between">
        <div className="min-w-0 space-y-2">
          <Badge variant={promUp ? "success" : "neutral"} pill>
            {promUp
              ? "● Prometheus kết nối"
              : loaded
                ? "○ Chưa có số liệu"
                : "○ Đang tải"}
          </Badge>
          <h1 className="text-2xl font-bold tracking-tight text-text-primary md:text-3xl">
            Platform Operations HUD & SRE Cockpit
          </h1>
          <p className="text-sm text-text-secondary md:text-base">
            Telemetry thật từ Prometheus (RPS, Latency, Error Rate theo gRPC
            service) & liên kết Distributed Tracing
          </p>
        </div>

        <div className="flex flex-col gap-2 sm:flex-row sm:flex-wrap lg:max-w-xl lg:justify-end">
          {linkAudit ? (
            <Link href="/admin/audit" variant="secondary" size="sm">
              Nhật ký kiểm toán
            </Link>
          ) : null}
          {linkUsers ? (
            <Link href="/admin/users" variant="secondary" size="sm">
              Quản lý người dùng
            </Link>
          ) : null}
          {linkListings ? (
            <Link href="/admin/listings" variant="secondary" size="sm">
              Kiểm duyệt tin đăng
            </Link>
          ) : null}
          {linkReports ? (
            <Link href="/admin/reports" variant="secondary" size="sm">
              Báo cáo vi phạm
            </Link>
          ) : null}
          {linkDisputes ? (
            <Link href="/admin/disputes" variant="secondary" size="sm">
              Khiếu nại
            </Link>
          ) : null}
          {linkReferrals ? (
            <Link href="/admin/referrals" variant="secondary" size="sm">
              Thưởng giới thiệu
            </Link>
          ) : null}
          <Link
            href={JAEGER_URL}
            target="_blank"
            rel="noreferrer"
            variant="ghost"
            size="sm"
          >
            Open Jaeger (:16686) ↗
          </Link>
          <Link
            href={KAFKA_UI_URL}
            target="_blank"
            rel="noreferrer"
            variant="ghost"
            size="sm"
          >
            Open Kafka UI (:8088) ↗
          </Link>
          <Link
            href={GRAFANA_URL}
            target="_blank"
            rel="noreferrer"
            variant="ghost"
            size="sm"
          >
            Grafana (:3003) ↗
          </Link>
        </div>
      </div>

      {banner && (
        <output className="block rounded-2xl border border-border-subtle bg-surface-muted px-4 py-3 text-sm font-medium text-text-warning md:px-6">
          {banner}
        </output>
      )}

      <div
        data-testid="cockpit_metrics"
        className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4 md:gap-6"
      >
        <Card padded>
          <div className="text-xs font-semibold uppercase tracking-wider text-text-secondary">
            Total Gateway Throughput
          </div>
          <div className="mt-3 flex items-baseline gap-2 text-2xl font-bold text-text-primary md:text-3xl">
            {promUp ? num(data?.total_rps, 1) : NO_DATA}{" "}
            <span className="text-sm font-medium text-text-secondary">
              req/sec
            </span>
          </div>
          <div className="mt-2 text-sm text-text-secondary">
            Tổng gRPC client rate của gateway (cửa sổ 1 phút)
          </div>
        </Card>

        <Card padded>
          <div className="text-xs font-semibold uppercase tracking-wider text-text-secondary">
            Average gRPC P95 Latency
          </div>
          <div className="mt-3 flex items-baseline gap-2 text-2xl font-bold text-text-primary md:text-3xl">
            {promUp ? num(data?.avg_latency_ms, 1) : NO_DATA}{" "}
            <span className="text-sm font-medium text-text-secondary">ms</span>
          </div>
          <div className="mt-2 text-sm text-text-secondary">
            Trung bình P95 các service đang có traffic (5 phút)
          </div>
        </Card>

        <Card padded>
          <div className="text-xs font-semibold uppercase tracking-wider text-text-secondary">
            24h Paid Orders
          </div>
          <div className="mt-3 flex items-baseline gap-2 text-2xl font-bold text-text-primary md:text-3xl">
            {count(data?.total_orders_24h)}{" "}
            <span className="text-sm font-medium text-text-secondary">đơn</span>
          </div>
          {typeof data?.total_orders_24h !== "number" && (
            <div className="mt-2 text-sm text-text-secondary">
              Chưa có dữ liệu (analytics chưa khả dụng)
            </div>
          )}
        </Card>

        <Card padded>
          <div className="text-xs font-semibold uppercase tracking-wider text-text-secondary">
            24h Gross Revenue (GMV)
          </div>
          <div className="mt-3 flex items-baseline gap-2 text-2xl font-bold text-text-primary md:text-3xl">
            {revenue(data?.total_revenue_24h)}
          </div>
          {typeof data?.total_revenue_24h !== "number" && (
            <div className="mt-2 text-sm text-text-secondary">
              Chưa có dữ liệu (analytics chưa khả dụng)
            </div>
          )}
        </Card>
      </div>

      <div className="grid grid-cols-1 gap-6 lg:grid-cols-3">
        <div data-testid="cockpit_health" className="min-w-0 lg:col-span-2">
          <Card>
            <CardHeader>
              <h2 className="text-base font-semibold text-text-primary">
                Microservices Health & RED Metrics Radar
              </h2>
              <span className="shrink-0 text-sm text-text-secondary">
                {services.length > 0
                  ? `${services.length} service theo dõi`
                  : "Chưa có dữ liệu"}
              </span>
            </CardHeader>

            {services.length === 0 ? (
              <p className="px-6 py-10 text-center text-sm text-text-secondary">
                Chưa có dữ liệu service.
              </p>
            ) : (
              <Table<ServiceHealth>
                caption="Microservices Health & RED Metrics Radar"
                columns={[
                  {
                    key: "name",
                    title: "Service Name",
                    sticky: true,
                    render: (s) => (
                      <span className="whitespace-nowrap font-mono font-semibold">
                        {s.name}
                      </span>
                    ),
                  },
                  {
                    key: "port",
                    title: "Port",
                    hideBelow: "md",
                    render: (s) => (
                      <span className="font-mono text-text-secondary">
                        :{s.port}
                      </span>
                    ),
                  },
                  {
                    key: "status",
                    title: "Status",
                    render: (s) => (
                      <Badge
                        variant={STATUS_TONE[s.status] ?? STATUS_TONE.UNKNOWN}
                        pill
                      >
                        {serviceHealthText(s.status)}
                      </Badge>
                    ),
                  },
                  {
                    key: "rps",
                    title: "RPS",
                    align: "right",
                    render: (s) => (
                      <span className="whitespace-nowrap font-mono">
                        {s.status !== "UNKNOWN" &&
                        promUp &&
                        s.status !== "NO_DATA"
                          ? num(s.rps, 1)
                          : NO_DATA}
                      </span>
                    ),
                  },
                  {
                    key: "p95",
                    title: "P95 Latency",
                    align: "right",
                    render: (s) => (
                      <span className="whitespace-nowrap font-mono">
                        {num(s.p95_latency_ms, 1, " ms")}
                      </span>
                    ),
                  },
                  {
                    key: "p99",
                    title: "P99 Latency",
                    align: "right",
                    hideBelow: "sm",
                    render: (s) => (
                      <span className="whitespace-nowrap font-mono">
                        {num(s.p99_latency_ms, 1, " ms")}
                      </span>
                    ),
                  },
                  {
                    key: "error_rate",
                    title: "Error Rate",
                    align: "right",
                    render: (s) => (
                      <span className="whitespace-nowrap font-mono">
                        {typeof s.error_rate === "number"
                          ? `${(s.error_rate * 100).toFixed(2)}%`
                          : NO_DATA}
                      </span>
                    ),
                  },
                ]}
                dataSource={services}
                rowKey="name"
              />
            )}
            <CardFooter>
              <span>
                Nguồn: gRPC client metrics của gateway. Error rate tính mọi mã
                gRPC khác OK (kể cả từ chối nghiệp vụ như hết hàng).
              </span>
            </CardFooter>
          </Card>
        </div>

        <div data-testid="cockpit_orders" className="min-w-0">
          <Card>
            <CardHeader>
              <h2 className="text-base font-semibold text-text-primary">
                Đơn hàng gần đây
              </h2>
              <Badge variant="neutral" pill>
                order_facts
              </Badge>
            </CardHeader>

            {orders.length === 0 ? (
              <p className="px-6 py-10 text-center text-sm text-text-secondary">
                {NO_DATA_TEXT}
              </p>
            ) : (
              <ul className="max-h-96 space-y-2 overflow-y-auto p-4 md:p-6">
                {orders.map((o) => (
                  <li
                    key={o.order_id}
                    className="flex items-center justify-between gap-3 rounded-xl border border-border-subtle bg-surface-muted px-4 py-3 text-sm"
                  >
                    <div className="min-w-0">
                      <div className="truncate font-mono font-semibold text-text-primary">
                        {o.order_id}
                      </div>
                      <div className="font-mono text-xs text-text-secondary">
                        {clock(o.paid_at)}
                      </div>
                    </div>
                    <div className="shrink-0 whitespace-nowrap font-mono font-semibold text-text-primary">
                      {revenue(o.total)}
                    </div>
                  </li>
                ))}
              </ul>
            )}

            <CardFooter>
              <span>
                Nguồn:{" "}
                <code className="font-mono text-text-primary">
                  order.events
                </code>{" "}
                → analytics (làm mới mỗi {pollMs / 1000}s)
              </span>
            </CardFooter>
          </Card>
        </div>
      </div>

      <TrackingQualityPanel quality={data?.tracking_quality} />

      <Card>
        <CardHeader>
          <div className="min-w-0">
            <h2 className="text-base font-semibold text-text-primary">
              Distributed Traces Inspection (W3C TraceContext)
            </h2>
            <p className="mt-1 text-sm text-text-secondary">
              Trace gần đây của gateway (1 giờ qua) từ Jaeger.
            </p>
          </div>
        </CardHeader>
        <div className="space-y-4 p-4 md:p-6">
          {traces.length > 0 && (
            <div
              data-testid="cockpit_traces"
              className="grid grid-cols-1 gap-4 md:grid-cols-3"
            >
              {traces.map((t) => (
                <a
                  key={t.trace_id}
                  href={t.jaeger_url}
                  target="_blank"
                  rel="noreferrer"
                  className="block min-w-0 rounded-2xl border border-border-subtle bg-surface-muted p-4 text-sm text-text-primary transition duration-150 hover:border-border-strong focus-visible:ring-2 focus-visible:ring-focus-ring"
                >
                  <div className="truncate font-mono text-text-link">
                    {t.trace_id}
                  </div>
                  <div className="mt-1 break-words font-semibold">
                    {t.operation}
                  </div>
                  <div className="mt-1 font-mono text-xs text-text-secondary">
                    {t.span_count} spans · {num(t.duration_ms, 1, " ms")} ·{" "}
                    {clock(t.started_at)}
                  </div>
                </a>
              ))}
            </div>
          )}

          <Link
            href={`${JAEGER_URL}/search?service=gateway`}
            target="_blank"
            rel="noreferrer"
            variant="secondary"
            size="sm"
            fullWidth="mobile"
          >
            Trace của gateway trên Jaeger ↗
          </Link>

          {traces.length === 0 && (
            <p className="text-sm text-text-secondary">
              {NO_DATA_TEXT} — dùng liên kết Jaeger ở trên.
            </p>
          )}
        </div>
      </Card>
    </div>
  );
}
