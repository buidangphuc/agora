import type { Metadata } from "next";

import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";

export const metadata: Metadata = { title: "Tuyên bố đồ án" };

export default function ProjectNoticePage() {
  return (
    <article className="mx-auto max-w-2xl">
      <PageHeader app="buyer" title="Tuyên bố đồ án & nghiên cứu kiến trúc" />
      <p className="leading-relaxed text-text-secondary">
        Toàn bộ giao diện và các luồng trải nghiệm này được xây dựng hoàn toàn
        vì mục đích{" "}
        <em>
          học tập, nghiên cứu kiến trúc Microservices gRPC, Event-Driven Kafka,
          CQRS & Saga Pattern
        </em>{" "}
        (tham khảo từ các mô hình TMĐT phổ biến),{" "}
        <strong>
          phi thương mại và hoàn toàn không có ý định sao chép/clone thương hiệu
        </strong>
        .
      </p>
    </article>
  );
}
