import type { ReportResult } from "@/lib/gateway/insights";
import type { GetAccountStatsResponse } from "@fe-platform/contract/platform/identity/v1/identity_pb";

import { Note, Report, UNAVAILABLE_TEXT, num, pct } from "./format";

const MIN_ANSWERS = 20;

export function AccountsPanel({
  result,
}: {
  result: ReportResult<GetAccountStatsResponse>;
}) {
  if (result.status !== "ok") {
    return (
      <Report testId="insights_accounts" title="Tài khoản">
        <Note>{UNAVAILABLE_TEXT}</Note>
      </Report>
    );
  }
  const { weeks, personalisation } = result.data;
  const accepted = Number(personalisation?.accepted ?? 0n);
  const refused = Number(personalisation?.refused ?? 0n);
  const answers = accepted + refused;
  return (
    <Report testId="insights_accounts" title="Tài khoản">
      <dl className="grid grid-cols-2 gap-x-4 gap-y-1 text-sm">
        <dt>Tài khoản mới trong {weeks.length} tuần</dt>
        <dd>{num(weeks.reduce((sum, w) => sum + w.newAccounts, 0n))}</dd>
        <dt>Đồng ý cá nhân hóa</dt>
        <dd>{num(accepted)}</dd>
        <dt>Từ chối cá nhân hóa</dt>
        <dd>{num(refused)}</dd>
        <dt>Chưa trả lời</dt>
        <dd>{num(personalisation?.noAnswer ?? 0n)}</dd>
        {answers >= MIN_ANSWERS ? (
          <>
            <dt>Tỷ lệ đồng ý trên số đã trả lời</dt>
            <dd>{pct(accepted / answers)}</dd>
          </>
        ) : null}
      </dl>
      {answers < MIN_ANSWERS ? (
        <Note>Cần ít nhất {MIN_ANSWERS} câu trả lời để tính tỷ lệ.</Note>
      ) : null}
      <Note>
        Khách chưa có tài khoản không được tính. Lựa chọn cookie trước khi đăng
        nhập không được ghi vào tài khoản, nên nhiều người nằm ở mục chưa trả
        lời.
      </Note>
    </Report>
  );
}
