import { VerificationStatus } from "@fe-platform/contract/platform/verification/v1/verification_pb";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Card, CardContent } from "@fe-platform/ui/adapters/Card";
import {
  rejectReasonText,
  verificationStatusLabel,
} from "../domain/verificationStatus";
import { KycUploadForm } from "./KycUploadForm";

export function VerificationPanel({
  status,
  rejectReasonCode = "",
}: {
  status: VerificationStatus;
  rejectReasonCode?: string;
}) {
  const canSubmit =
    status !== VerificationStatus.PENDING &&
    status !== VerificationStatus.VERIFIED;
  return (
    <Card>
      <CardContent>
        <div className="space-y-4">
          <p className="text-lg font-semibold">
            {verificationStatusLabel(status)}
          </p>
          {status === VerificationStatus.REJECTED && (
            <Alert
              type="error"
              description={rejectReasonText(rejectReasonCode)}
            />
          )}
          {canSubmit && <KycUploadForm />}
        </div>
      </CardContent>
    </Card>
  );
}
