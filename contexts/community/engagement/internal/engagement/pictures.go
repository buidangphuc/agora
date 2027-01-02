package engagement

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/objects"
	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store"
)

const (
	MaxPictureBytes       = int64(5 << 20)
	MaxOpenPictureUploads = 30
	PictureUploadTTL      = 10 * time.Minute
	EvidenceLinkTTL       = 5 * time.Minute
	HiddenPictureLinkTTL  = 5 * time.Minute
	PictureAttachWindow   = 30 * time.Minute
	PictureSweepAfter     = time.Hour
	pictureSweepBatch     = 100
)

var (
	ErrPicturePurpose        = errors.New("purpose is required")
	ErrPictureType           = errors.New("content_type must be image/jpeg, image/png or image/webp")
	ErrPictureSize           = errors.New("size_bytes must be between 1 and 5242880")
	ErrPictureNotYours       = errors.New("the picture was not uploaded by you for this form")
	ErrPictureNotUploaded    = errors.New("the picture has not been uploaded")
	ErrPictureObjectMismatch = errors.New("the uploaded picture does not match what was asked for")
	ErrPictureStorage        = errors.New("picture storage unavailable")
)

type PictureUpload struct {
	URL       string
	Key       string
	ExpiresAt time.Time
}

type Pictures struct {
	repo     store.UploadRepository
	review   objects.Store
	evidence objects.Store
	hidden   objects.Store
	now      func() time.Time
}

func NewPictures(repo store.UploadRepository, review, evidence, hidden objects.Store) *Pictures {
	return &Pictures{repo: repo, review: review, evidence: evidence, hidden: hidden, now: time.Now}
}

var pictureExtensions = map[string]string{"image/jpeg": ".jpg", "image/png": ".png", "image/webp": ".webp"}

func (p *Pictures) bucket(purpose string) objects.Store {
	if purpose == store.UploadPurposeEvidence {
		return p.evidence
	}
	return p.review
}

func (p *Pictures) CreateUpload(
	ctx context.Context, userID string, purpose engagementv1.PicturePurpose, contentType string, size int64,
) (PictureUpload, error) {
	if p == nil {
		return PictureUpload{}, ErrPictureStorage
	}
	stored := map[engagementv1.PicturePurpose]string{
		engagementv1.PicturePurpose_PICTURE_PURPOSE_REVIEW:           store.UploadPurposeReview,
		engagementv1.PicturePurpose_PICTURE_PURPOSE_DISPUTE_EVIDENCE: store.UploadPurposeEvidence,
	}[purpose]
	if stored == "" {
		return PictureUpload{}, ErrPicturePurpose
	}
	ext, known := pictureExtensions[contentType]
	if !known {
		return PictureUpload{}, ErrPictureType
	}
	if size < 1 || size > MaxPictureBytes {
		return PictureUpload{}, ErrPictureSize
	}
	now := p.now().UTC()
	up := store.Upload{
		Key: uuid.NewString() + ext, UserID: userID, Purpose: stored, ContentType: contentType, Size: size,
		CreatedAt: now, ExpiresAt: now.Add(PictureUploadTTL),
	}
	url, err := p.bucket(stored).PresignPut(ctx, up.Key, contentType, size, PictureUploadTTL)
	if err != nil {
		return PictureUpload{}, fmt.Errorf("%w: %w", ErrPictureStorage, err)
	}
	if err := p.repo.CreateUpload(ctx, up, MaxOpenPictureUploads); err != nil {
		return PictureUpload{}, fmt.Errorf("create picture upload: %w", err)
	}
	return PictureUpload{URL: url, Key: up.Key, ExpiresAt: up.ExpiresAt}, nil
}

func (p *Pictures) Check(ctx context.Context, userID, purpose string, keys []string) error {
	if len(keys) == 0 {
		return nil
	}
	if p == nil {
		return ErrPictureNotYours
	}
	uploads, err := p.repo.Uploads(ctx, userID, purpose, keys)
	if err != nil {
		return fmt.Errorf("read picture uploads: %w", err)
	}
	for _, key := range keys {
		if _, ok := uploads[key]; !ok {
			return ErrPictureNotYours
		}
	}
	for _, key := range keys {
		up := uploads[key]
		if p.now().After(up.ExpiresAt.Add(PictureAttachWindow)) {
			return ErrPictureNotUploaded
		}
		info, err := p.bucket(purpose).Stat(ctx, key)
		if errors.Is(err, objects.ErrNotFound) {
			return ErrPictureNotUploaded
		}
		if err != nil {
			return fmt.Errorf("%w: %w", ErrPictureStorage, err)
		}
		if info.Size != up.Size || info.ContentType != up.ContentType {
			if err := p.bucket(purpose).Delete(ctx, key); err != nil {
				return fmt.Errorf("%w: %w", ErrPictureStorage, err)
			}
			return ErrPictureObjectMismatch
		}
	}
	return nil
}

func (p *Pictures) ReviewLinks(r store.Review) []string {
	if p == nil || len(r.MediaURLs) == 0 ||
		(r.PictureLocation != store.PicturesPublic && r.PictureLocation != store.PicturesClearing) {
		return nil
	}
	out := make([]string, len(r.MediaURLs))
	for i, key := range r.MediaURLs {
		out[i] = p.review.PublicURL(key)
	}
	return out
}

func (p *Pictures) HiddenReviewLinks(ctx context.Context, r store.Review) ([]string, error) {
	if p == nil || r.PictureLocation != store.PicturesPrivate {
		return p.ReviewLinks(r), nil
	}
	return signedLinks(ctx, p.hidden, r.MediaURLs, HiddenPictureLinkTTL)
}

func (p *Pictures) EvidenceLinks(ctx context.Context, keys []string) ([]string, error) {
	if p == nil {
		return nil, nil
	}
	return signedLinks(ctx, p.evidence, keys, EvidenceLinkTTL)
}

func signedLinks(ctx context.Context, bucket objects.Store, keys []string, ttl time.Duration) ([]string, error) {
	if len(keys) == 0 {
		return nil, nil
	}
	out := make([]string, len(keys))
	for i, key := range keys {
		url, err := bucket.PresignGet(ctx, key, ttl)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrPictureStorage, err)
		}
		out[i] = url
	}
	return out, nil
}

func (p *Pictures) Sweep(ctx context.Context, now time.Time) (int, error) {
	var (
		swept int
		after string
		errs  []error
	)
	for {
		due, err := p.repo.ExpiredUploads(ctx, now.Add(-PictureSweepAfter), after, pictureSweepBatch)
		if err != nil {
			return swept, errors.Join(append(errs, fmt.Errorf("list expired pictures: %w", err))...)
		}
		for _, up := range due {
			after = up.Key
			if up.Unsettled {
				continue
			}
			if err := p.sweepOne(ctx, up); err != nil {
				errs = append(errs, err)
				continue
			}
			swept++
		}
		if len(due) < pictureSweepBatch {
			return swept, errors.Join(errs...)
		}
	}
}

func (p *Pictures) sweepOne(ctx context.Context, up store.ExpiredUpload) error {
	if !up.Attached {
		if err := p.bucket(up.Purpose).Delete(ctx, up.Key); err != nil {
			return fmt.Errorf("delete abandoned picture: %w", err)
		}
	} else if up.PrivateReview != "" {
		if err := p.deleteRefilled(ctx, up.PrivateReview, up.Key); err != nil {
			return fmt.Errorf("delete picture of a hidden review: %w", err)
		}
	}
	if err := p.repo.DeleteUpload(ctx, up.Key); err != nil {
		return fmt.Errorf("forget picture upload: %w", err)
	}
	return nil
}

func (p *Pictures) deleteRefilled(ctx context.Context, reviewID, key string) error {
	return p.repo.WithReviewPictures(ctx, reviewID, func(r store.ReviewPictures, _ func(string) error) error {
		if r.Location != store.PicturesPrivate {
			return nil
		}
		return p.review.Delete(ctx, key)
	})
}

type UserEraser interface {
	Erase(ctx context.Context, userID string) (int64, error)
}

type pictureEraser struct {
	pictures *Pictures
	next     UserEraser
}

func (p *Pictures) Eraser(next UserEraser) UserEraser { return pictureEraser{pictures: p, next: next} }

func (e pictureEraser) Erase(ctx context.Context, userID string) (int64, error) {
	evidence, review, err := e.pictures.repo.PicturesToErase(ctx, userID)
	if err != nil {
		return 0, fmt.Errorf("pictures to erase: %w", err)
	}
	for bucket, keys := range map[objects.Store][]string{e.pictures.evidence: evidence, e.pictures.review: review, e.pictures.hidden: review} {
		for _, key := range keys {
			if err := bucket.Delete(ctx, key); err != nil {
				return 0, fmt.Errorf("delete picture: %w", err)
			}
		}
	}
	return e.next.Erase(ctx, userID)
}
