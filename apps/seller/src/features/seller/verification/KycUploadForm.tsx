"use client";

import { useAsyncAction } from "@fe-platform/ui";
import { useRouter } from "next/navigation";
import { useRef, useState } from "react";

import {
  KYC_DOCUMENT_TYPES,
  kycDocumentTypeText,
} from "@fe-platform/contract/views/kyc";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Checkbox } from "@fe-platform/ui/adapters/Checkbox";
import { Select } from "@fe-platform/ui/adapters/Select";

import { validateKycFiles } from "../domain/verificationStatus";
import { createKycUploadUrlAction, submitKycAction } from "./actions";

const DOCUMENT_TYPES = KYC_DOCUMENT_TYPES.map((type) => ({
  value: String(type),
  label: kycDocumentTypeText(type),
}));

const UPLOAD_FAILED = "Tải tệp thất bại, vui lòng thử lại";

export function KycUploadForm() {
  const router = useRouter();
  const [files, setFiles] = useState<File[]>([]);
  const [documentType, setDocumentType] = useState("");
  const [consent, setConsent] = useState(false);
  const { isRunning: pending, run } = useAsyncAction();
  const [error, setError] = useState("");
  const busy = useRef(false);
  const refs = useRef(new Map<File, { uploadUrl: string; docRef: string }>());

  const validation = validateKycFiles(files);
  const canSubmit = validation.ok && documentType !== "" && consent && !pending;

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    if (!canSubmit || busy.current) return;
    busy.current = true;
    setError("");
    await run(async () => {
      try {
        const docRefs: string[] = [];
        for (const file of files) {
          let issued = refs.current.get(file);
          if (!issued) {
            const res = await createKycUploadUrlAction(file.type, file.size);
            if (!res.ok || !res.data) {
              setError(res.ok ? UPLOAD_FAILED : res.error);
              return;
            }
            issued = res.data;
            refs.current.set(file, issued);
          }
          let put: Response;
          try {
            put = await fetch(issued.uploadUrl, {
              method: "PUT",
              headers: { "Content-Type": file.type },
              body: file,
            });
          } catch {
            refs.current.delete(file);
            setError(UPLOAD_FAILED);
            return;
          }
          if (!put.ok) {
            refs.current.delete(file);
            setError(UPLOAD_FAILED);
            return;
          }
          const ref = issued.docRef;
          docRefs.push(ref);
        }
        const res = await submitKycAction(Number(documentType), docRefs);
        if (!res.ok) {
          setError(res.error);
          return;
        }
        router.refresh();
      } finally {
        busy.current = false;
      }
    });
  }

  return (
    <form onSubmit={submit} noValidate className="max-w-xl space-y-4">
      <Select
        label="Loại giấy tờ"
        placeholder="Chọn loại giấy tờ"
        options={DOCUMENT_TYPES}
        value={documentType}
        disabled={pending}
        onChange={(e) => setDocumentType(e.target.value)}
      />
      <div className="space-y-2">
        <input
          type="file"
          multiple
          accept="image/jpeg,image/png,application/pdf"
          disabled={pending}
          aria-label="Tệp giấy tờ"
          onChange={(e) => {
            refs.current = new Map();
            setError("");
            setFiles(Array.from(e.target.files ?? []));
          }}
        />
        {validation.limitError && (
          <p role="alert" className="text-sm text-text-danger">
            {validation.limitError}
          </p>
        )}
        <ul className="space-y-1">
          {files.map((file, i) => (
            <li key={`${file.name}-${i}`} className="text-sm">
              {file.name}
              {validation.fileErrors[i] && (
                <span className="ml-2 text-text-danger">
                  {validation.fileErrors[i]}
                </span>
              )}
            </li>
          ))}
        </ul>
      </div>
      <Checkbox
        label="Tôi đồng ý cho phép Agora xử lý giấy tờ để xác minh danh tính"
        checked={consent}
        onCheckedChange={(v) => setConsent(v === true)}
      />
      {error && <Alert type="error" description={error} />}
      <Button type="submit" disabled={!canSubmit} isLoading={pending}>
        Gửi hồ sơ xác minh
      </Button>
    </form>
  );
}
