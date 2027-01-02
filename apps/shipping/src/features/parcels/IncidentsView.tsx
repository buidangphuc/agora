import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";

import { IncidentBoard } from "./IncidentBoard";
import { ParcelTable } from "./ParcelTable";
import type { ParcelRow } from "./domain/rows";

export function IncidentsView({
  failed,
  stuck,
  lost,
  canEdit,
  problem,
}: {
  failed: ParcelRow[];
  stuck: ParcelRow[];
  lost: ParcelRow[];
  canEdit: boolean;
  problem?: string;
}) {
  return (
    <div className="space-y-6">
      <PageHeader app="work" title="Sự cố" />
      <section className="space-y-2">
        {problem ? null : (
          <h2 className="font-semibold text-text-primary">
            Giao không thành công
          </h2>
        )}
        <IncidentBoard rows={failed} canEdit={canEdit} problem={problem} />
      </section>
      {problem ? null : (
        <>
          <section className="space-y-2">
            <h2 className="font-semibold text-text-primary">Đứng yên</h2>
            <ParcelTable
              caption="Đứng yên"
              listPath="/incidents"
              rows={stuck}
            />
          </section>
          <section className="space-y-2">
            <h2 className="font-semibold text-text-primary">
              Thất lạc và hư hỏng
            </h2>
            <ParcelTable
              caption="Thất lạc và hư hỏng"
              listPath="/incidents"
              rows={lost}
            />
          </section>
        </>
      )}
    </div>
  );
}
