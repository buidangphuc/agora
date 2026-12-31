import {
  KycRejectReason,
  VerificationStatus,
} from "@fe-platform/contract/platform/verification/v1/verification_pb";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Card, CardContent } from "@fe-platform/ui/adapters/Card";
import {
  rejectReasonText,
  verificationStatusLabel,
} from "../domain/verificationStatus";
import { KycUploadForm } from "./KycUploadForm";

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
          <p className="text-lg font-semibold">
            {verificationStatusLabel(status)}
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
