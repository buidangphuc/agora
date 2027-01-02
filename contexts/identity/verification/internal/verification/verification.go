package verification

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/buidangphuc/agora/contexts/identity/verification/internal/objects"
	"github.com/buidangphuc/agora/contexts/identity/verification/internal/store"
	verificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/verification/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
)

const (
	MaxUploadBytes  = 5 << 20
	MaxDocuments    = 3
	MaxOpenGrants   = 10
	uploadGrantTTL  = 15 * time.Minute
	documentURLTTL  = 5 * time.Minute
	defaultPageSize = 20
	maxPageSize     = 100
	maxBadgeUserIDs = 50
)

var (
	ErrInvalidUpload   = errors.New("content_type must be image/jpeg, image/png or application/pdf and size_bytes between 1 and 5242880")
	ErrUploadType      = fmt.Errorf("%w", ErrInvalidUpload)
	ErrUploadSize      = fmt.Errorf("%w", ErrInvalidUpload)
	ErrTooManyDocs     = errors.New("at most 3 documents per submission")
	ErrObjectMissing   = errors.New("document has not been uploaded")
	ErrObjectMismatch  = errors.New("uploaded document does not match its upload grant")
	ErrDocumentChanged = errors.New("document changed after it was submitted")
	ErrInvalidReason   = errors.New("reject_reason must be a known reason when rejecting and unspecified when approving")
	ErrInvalidStatus   = errors.New("status filter must be PENDING, VERIFIED or REJECTED")
	ErrInvalidCursor   = errors.New("invalid page cursor")
	ErrInvalidIndex    = errors.New("document index out of range")
	ErrInvalidIDs      = errors.New("user_ids must contain between 1 and 50 ids")
	ErrNoObjectStorage = errors.New("object storage is not configured")

	errNoETag = errors.New("object storage returned no ETag")

	docRefPattern = regexp.MustCompile(`^kyc/[A-Za-z0-9_-]+/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
)

var allowedContentTypes = map[string]bool{"image/jpeg": true, "image/png": true, "application/pdf": true}

type Option func(*VerificationService)

func WithObjects(o objects.Store) Option { return func(s *VerificationService) { s.objs = o } }

func WithClock(c func() time.Time) Option { return func(s *VerificationService) { s.now = c } }

type Upload struct {
	URL       string
	DocRef    string
	ExpiresAt time.Time
}

type Page struct {
	Submissions []store.Submission
	NextCursor  string
}

var (
	ErrEmptyUser      = errors.New("user id is required")
	ErrInvalidDocType = errors.New("document_type must be a national id, a passport or a business licence")
	ErrEmptyDocRef    = errors.New("doc_ref is required")
	ErrEmptyID        = errors.New("submission id is required")
	ErrInvalidReview  = errors.New("review_decision must be APPROVE or REJECT")
)

type VerificationService struct {
	repo store.KycRepository
	objs objects.Store
	now  func() time.Time
}

func NewVerificationService(repo store.KycRepository, opts ...Option) *VerificationService {
	s := &VerificationService{repo: repo, now: func() time.Time { return time.Now().UTC() }}
	for _, o := range opts {
		o(s)
	}
	return s
}

func (s *VerificationService) Submit(ctx context.Context, userID, docType, docRef string) (*store.Submission, error) {
	if userID == "" {
		return nil, ErrEmptyUser
	}
	if _, ok := enumtext.Parse[verificationv1.KycDocumentType](docType); !ok {
		return nil, ErrInvalidDocType
	}
	if strings.TrimSpace(docRef) == "" {
		return nil, ErrEmptyDocRef
	}
	sub := &store.Submission{
		ID:      "kyc_" + uuid.NewString(),
		UserID:  userID,
		DocType: docType,
		DocRef:  docRef,
		Status:  store.StatusPending,
	}
	return s.repo.Create(ctx, sub)
}

func (s *VerificationService) GetStatus(ctx context.Context, userID string) (store.Status, bool, error) {
	if userID == "" {
		return "", false, ErrEmptyUser
	}
	sub, err := s.repo.GetLatestByUser(ctx, userID)
	if errors.Is(err, store.ErrNotFound) {
		return store.StatusPending, false, nil
	}
	if err != nil {
		return "", false, err
	}
	return sub.Status, badgeFor(sub.Status), nil
}

func (s *VerificationService) Get(ctx context.Context, id string) (*store.Submission, error) {
	if id == "" {
		return nil, ErrEmptyID
	}
	return s.repo.GetByID(ctx, id)
}

func (s *VerificationService) Review(ctx context.Context, id string, decision verificationv1.KycDecision) (store.Status, error) {
	if id == "" {
		return "", ErrEmptyID
	}
	if enumtext.Of(decision) == "" {
		return "", ErrInvalidReview
	}
	next := store.StatusRejected
	if decision == verificationv1.KycDecision_KYC_DECISION_APPROVE {
		next = store.StatusVerified
		if err := s.CheckDocuments(ctx, id); err != nil {
			return "", err
		}
	}
	sub, err := s.repo.UpdateStatus(ctx, id, next, time.Now().UTC())
	if err != nil {
		return "", err
	}
	return sub.Status, nil
}

func badgeFor(status store.Status) bool {
	return status == store.StatusVerified
}

func (s *VerificationService) CreateUpload(ctx context.Context, userID, contentType string, size int64) (*Upload, error) {
	if userID == "" {
		return nil, ErrEmptyUser
	}
	if !allowedContentTypes[contentType] {
		return nil, ErrUploadType
	}
	if size < 1 || size > MaxUploadBytes {
		return nil, ErrUploadSize
	}
	if s.objs == nil {
		return nil, ErrNoObjectStorage
	}
	now := s.now()
	key := "kyc/" + userID + "/" + uuid.NewString()
	url, err := s.objs.PresignPut(ctx, key, contentType, size, uploadGrantTTL)
	if err != nil {
		return nil, err
	}
	g := &store.Grant{ObjectKey: key, UserID: userID, ContentType: contentType, SizeBytes: size, IssuedAt: now, ExpiresAt: now.Add(uploadGrantTTL)}
	if err := s.repo.CreateGrant(ctx, g, MaxOpenGrants, now); err != nil {
		return nil, err
	}
	return &Upload{URL: url, DocRef: key, ExpiresAt: g.ExpiresAt}, nil
}

func (s *VerificationService) SubmitDocuments(ctx context.Context, userID, docType string, refs []string) (*store.Submission, error) {
	if userID == "" {
		return nil, ErrEmptyUser
	}
	if _, ok := enumtext.Parse[verificationv1.KycDocumentType](docType); !ok {
		return nil, ErrInvalidDocType
	}
	if len(refs) == 0 || strings.TrimSpace(refs[0]) == "" {
		return nil, ErrEmptyDocRef
	}
	if len(refs) > MaxDocuments {
		return nil, ErrTooManyDocs
	}
	for _, r := range refs {
		if !docRefPattern.MatchString(r) {
			return nil, store.ErrGrantInvalid
		}
	}
	if s.objs == nil {
		return nil, ErrNoObjectStorage
	}
	sub := &store.Submission{
		ID:      "kyc_" + uuid.NewString(),
		UserID:  userID,
		DocType: docType,
		Status:  store.StatusPending,
	}
	return s.repo.SubmitWithDocuments(ctx, sub, refs, s.now(), func(grants []store.Grant) error {
		return s.verifyObjects(ctx, grants)
	})
}

func (s *VerificationService) verifyObjects(ctx context.Context, grants []store.Grant) error {
	for i, g := range grants {
		info, err := s.objs.Stat(ctx, g.ObjectKey)
		if errors.Is(err, objects.ErrNotFound) {
			return ErrObjectMissing
		}
		if err != nil {
			return err
		}
		if info.Size != g.SizeBytes || info.Size > MaxUploadBytes || info.ContentType != g.ContentType {
			if derr := s.objs.Delete(ctx, g.ObjectKey); derr != nil {
				return derr
			}
			return ErrObjectMismatch
		}
		if info.ETag == "" {
			return errNoETag
		}
		grants[i].ETag = info.ETag
	}
	return nil
}

func (s *VerificationService) CheckDocuments(ctx context.Context, submissionID string) error {
	docs, err := s.repo.ListDocuments(ctx, submissionID)
	if err != nil {
		return err
	}
	for _, d := range docs {
		if err := s.checkDocument(ctx, d); err != nil {
			return err
		}
	}
	return nil
}

func (s *VerificationService) checkDocument(ctx context.Context, d store.Document) error {
	if s.objs == nil {
		return ErrNoObjectStorage
	}
	info, err := s.objs.Stat(ctx, d.ObjectKey)
	if errors.Is(err, objects.ErrNotFound) {
		return ErrDocumentChanged
	}
	if err != nil {
		return err
	}
	if info.ETag == "" || info.ETag != d.ETag {
		return ErrDocumentChanged
	}
	return nil
}

func (s *VerificationService) Latest(ctx context.Context, userID string) (*store.Submission, error) {
	if userID == "" {
		return nil, ErrEmptyUser
	}
	sub, err := s.repo.GetLatestByUser(ctx, userID)
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil
	}
	return sub, err
}

func ValidateReason(decision verificationv1.KycDecision, reason verificationv1.KycRejectReason) error {
	if decision == verificationv1.KycDecision_KYC_DECISION_APPROVE {
		if reason != verificationv1.KycRejectReason_KYC_REJECT_REASON_UNSPECIFIED {
			return ErrInvalidReason
		}
		return nil
	}
	if enumtext.Of(reason) == "" {
		return ErrInvalidReason
	}
	return nil
}

func (s *VerificationService) ReviewWithReason(ctx context.Context, id string, decision verificationv1.KycDecision, reason verificationv1.KycRejectReason) (store.Status, error) {
	if id == "" {
		return "", ErrEmptyID
	}
	if enumtext.Of(decision) == "" {
		return "", ErrInvalidReview
	}
	if err := ValidateReason(decision, reason); err != nil {
		return "", err
	}
	if decision == verificationv1.KycDecision_KYC_DECISION_APPROVE {
		return s.Review(ctx, id, decision)
	}
	sub, err := s.repo.ReviewWithReason(ctx, id, store.StatusRejected, enumtext.Of(reason), s.now())
	if err != nil {
		return "", err
	}
	return sub.Status, nil
}

func (s *VerificationService) List(ctx context.Context, status store.Status, cursor string, size int32) (*Page, error) {
	switch status {
	case "", store.StatusPending, store.StatusVerified, store.StatusRejected:
	default:
		return nil, ErrInvalidStatus
	}
	limit := int(size)
	if limit <= 0 {
		limit = defaultPageSize
	}
	if limit > maxPageSize {
		limit = maxPageSize
	}
	f := store.ListFilter{Status: status, Limit: limit + 1}
	if cursor != "" {
		raw, err := base64.RawURLEncoding.DecodeString(cursor)
		if err != nil {
			return nil, ErrInvalidCursor
		}
		nanos, id, ok := strings.Cut(string(raw), "|")
		n, perr := strconv.ParseInt(nanos, 10, 64)
		if !ok || perr != nil || id == "" {
			return nil, ErrInvalidCursor
		}
		f.HasCursor, f.AfterAt, f.AfterID = true, time.Unix(0, n).UTC(), id
	}
	rows, err := s.repo.ListSubmissions(ctx, f)
	if err != nil {
		return nil, err
	}
	page := &Page{Submissions: rows}
	if len(rows) > limit {
		page.Submissions = rows[:limit]
		last := page.Submissions[limit-1]
		page.NextCursor = base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(last.CreatedAt.UnixNano(), 10) + "|" + last.ID))
	}
	return page, nil
}

func (s *VerificationService) Document(ctx context.Context, submissionID string, index int32) (*store.Submission, store.Document, error) {
	sub, err := s.Get(ctx, submissionID)
	if err != nil {
		return nil, store.Document{}, err
	}
	docs, err := s.repo.ListDocuments(ctx, submissionID)
	if err != nil {
		return nil, store.Document{}, err
	}
	if index < 0 || int(index) >= len(docs) {
		return nil, store.Document{}, ErrInvalidIndex
	}
	if docs[index].DeletedAt != nil {
		return nil, store.Document{}, store.ErrNotFound
	}
	return sub, docs[index], nil
}

func (s *VerificationService) DocumentURL(ctx context.Context, d store.Document) (string, time.Time, error) {
	if err := s.checkDocument(ctx, d); err != nil {
		return "", time.Time{}, err
	}
	exp := s.now().Add(documentURLTTL)
	url, err := s.objs.PresignGet(ctx, d.ObjectKey, documentURLTTL)
	return url, exp, err
}

func (s *VerificationService) Badges(ctx context.Context, ids []string) (map[string]bool, []string, error) {
	seen := map[string]bool{}
	var distinct []string
	for _, id := range ids {
		if id != "" && !seen[id] {
			seen[id] = true
			distinct = append(distinct, id)
		}
	}
	if len(ids) == 0 || len(ids) > maxBadgeUserIDs || len(distinct) == 0 {
		return nil, nil, ErrInvalidIDs
	}
	st, err := s.repo.LatestStatuses(ctx, distinct)
	if err != nil {
		return nil, nil, err
	}
	out := make(map[string]bool, len(distinct))
	for _, id := range distinct {
		out[id] = badgeFor(st[id])
	}
	return out, distinct, nil
}

// ContentTypes returns the content types a KYC document may have, sorted.
func ContentTypes() []string {
	return slices.Sorted(maps.Keys(allowedContentTypes))
}
