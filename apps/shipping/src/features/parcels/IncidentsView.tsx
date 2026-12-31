import { IncidentBoard } from "./IncidentBoard";
import { ParcelTable } from "./ParcelTable";
import { Problem } from "./Problem";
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
      <h1 className="text-2xl font-bold text-text-primary">Sự cố</h1>
      {problem ? (
        <Problem kind={problem} />
      ) : (
        <>
          <section className="space-y-2">
            <h2 className="font-semibold text-text-primary">
              Giao không thành công
            </h2>
            <IncidentBoard rows={failed} canEdit={canEdit} />
          </section>
          <section className="space-y-2">
            <h2 className="font-semibold text-text-primary">Đứng yên</h2>
            <ParcelTable caption="Đứng yên" rows={stuck} />
          </section>
          <section className="space-y-2">
            <h2 className="font-semibold text-text-primary">
              Thất lạc và hư hỏng
            </h2>
            <ParcelTable caption="Thất lạc và hư hỏng" rows={lost} />
          </section>
        </>
      )}
    </div>
  );
}
