import {
  KycRejectReason,
  VerificationStatus,
} from "@fe-platform/contract/platform/verification/v1/verification_pb";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Card, CardContent } from "@fe-platform/ui/adapters/Card";
import {
  type StatusMeaning,
  StatusTag,
} from "@fe-platform/ui/adapters/StatusTag";
import {
  rejectReasonText,
  verificationStatusLabel,
} from "../domain/verificationStatus";
import { KycUploadForm } from "./KycUploadForm";

const MEANINGS: Partial<Record<VerificationStatus, StatusMeaning>> = {
  [VerificationStatus.NOT_SUBMITTED]: "stopped",
  [VerificationStatus.PENDING]: "waiting",
  [VerificationStatus.VERIFIED]: "done",
  [VerificationStatus.REJECTED]: "refused",
};

export function VerificationPanel({
  status,
  rejectReason = KycRejectReason.UNSPECIFIED,
}: {
  status: VerificationStatus;
  rejectReason?: KycRejectReason;
}) {
  const canSubmit =
    status === VerificationStatus.NOT_SUBMITTED ||
    status === VerificationStatus.REJECTED;
  return (
    <Card>
      <CardContent>
        <div className="space-y-4">
          <p>
            <StatusTag meaning={MEANINGS[status] ?? "stopped"}>
              {verificationStatusLabel(status)}
            </StatusTag>
          </p>
          {status === VerificationStatus.REJECTED && (
            <Alert type="error" description={rejectReasonText(rejectReason)} />
          )}
          {canSubmit && <KycUploadForm />}
        </div>
      </CardContent>
    </Card>
  );
}
