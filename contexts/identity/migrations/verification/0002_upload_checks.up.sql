DELETE FROM kyc_documents WHERE content_type NOT IN ('application/pdf', 'image/jpeg', 'image/png') OR size_bytes NOT BETWEEN 1 AND 5242880;
DELETE FROM kyc_upload_grants WHERE content_type NOT IN ('application/pdf', 'image/jpeg', 'image/png') OR size_bytes NOT BETWEEN 1 AND 5242880;

ALTER TABLE kyc_documents
    ADD CONSTRAINT kyc_documents_content_type_check CHECK (content_type IN ('application/pdf', 'image/jpeg', 'image/png')),
    ADD CONSTRAINT kyc_documents_size_check CHECK (size_bytes BETWEEN 1 AND 5242880);
ALTER TABLE kyc_upload_grants
    ADD CONSTRAINT kyc_upload_grants_content_type_check CHECK (content_type IN ('application/pdf', 'image/jpeg', 'image/png')),
    ADD CONSTRAINT kyc_upload_grants_size_check CHECK (size_bytes BETWEEN 1 AND 5242880);
