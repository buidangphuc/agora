package store_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store"
)

const (
	uploadA = "0f8fad5b-d9cb-469f-a165-70867728950a.jpg"
	uploadB = "0f8fad5b-d9cb-469f-a165-70867728950b.jpg"
	uploadC = "0f8fad5b-d9cb-469f-a165-70867728950c.jpg"
	uploadD = "0f8fad5b-d9cb-469f-a165-70867728950d.jpg"
	uploadE = "0f8fad5b-d9cb-469f-a165-70867728950e.jpg"
)

func TestPictureUploadsAreCappedReadByOwnerAndForgottenOnErasure(t *testing.T) {
	pool := testPool(t)
	repo := eraser(t, pool)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Microsecond)
	up := func(key, user, purpose string) store.Upload {
		return store.Upload{Key: key, UserID: user, Purpose: purpose, ContentType: "image/jpeg", Size: 10, CreatedAt: now, ExpiresAt: now.Add(time.Minute)}
	}
	for _, u := range []store.Upload{
		up(uploadA, "victim", store.UploadPurposeReview),
		up(uploadB, "victim", store.UploadPurposeReview),
		up(uploadC, "victim", store.UploadPurposeEvidence),
	} {
		if err := repo.CreateUpload(ctx, u, 3); err != nil {
			t.Fatal(err)
		}
	}
	if err := repo.CreateUpload(ctx, up(uploadD, "victim", store.UploadPurposeReview), 3); !errors.Is(err, store.ErrUploadLimit) {
		t.Errorf("past the cap: %v", err)
	}
	renewed := up(uploadD, "victim", store.UploadPurposeReview)
	renewed.CreatedAt = now.Add(time.Hour)
	if err := repo.CreateUpload(ctx, renewed, 3); !errors.Is(err, store.ErrUploadLimit) {
		t.Errorf("past the cap with expired uploads that are not swept: %v", err)
	}
	if err := repo.CreateUpload(ctx, up(uploadD, "other", store.UploadPurposeReview), 3); err != nil {
		t.Fatal(err)
	}

	keys := []string{uploadA, uploadC, uploadD}
	got, err := repo.Uploads(ctx, "victim", store.UploadPurposeReview, keys)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[uploadA].Size != 10 || got[uploadA].ContentType != "image/jpeg" {
		t.Errorf("uploads = %+v", got)
	}

	seedReview(t, pool, "r-1", "l-1", "victim", "V", 5, "ok")
	exec(t, pool, `UPDATE reviews SET media_urls = $1 WHERE user_id = 'victim'`, []string{uploadA})
	seedDispute(t, pool, "d-1", "victim", "seller", "OPEN")
	exec(t, pool, `UPDATE disputes SET evidence_urls = $1 WHERE claimant_id = 'victim'`, []string{testKey})

	if err := repo.CreateUpload(ctx, up(uploadE, "victim", store.UploadPurposeReview), 3); err != nil {
		t.Errorf("a picture of a posted review still uses the allowance: %v", err)
	}
	if err := repo.DeleteUpload(ctx, uploadE); err != nil {
		t.Fatal(err)
	}

	evidence, review, err := repo.PicturesToErase(ctx, "victim")
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(evidence)
	if want := []string{testKey, uploadC}; !slices.Equal(evidence, slices.Sorted(slices.Values(want))) {
		t.Errorf("evidence = %v", evidence)
	}
	if !slices.Equal(review, []string{uploadB}) {
		t.Errorf("review pictures of no review = %v", review)
	}

	eraseOK(t, repo, "victim")
	if n := countWhere(t, pool, "picture_uploads", "user_id = 'victim'"); n != 0 {
		t.Errorf("uploads left = %d", n)
	}
	if n := countWhere(t, pool, "picture_uploads", "user_id = 'other'"); n != 1 {
		t.Errorf("uploads of another user = %d", n)
	}

	if due, err := repo.ExpiredUploads(ctx, now, "", 10); err != nil || len(due) != 0 {
		t.Errorf("before expiry: %+v, %v", due, err)
	}
	later := now.Add(time.Hour)
	first, err := repo.ExpiredUploads(ctx, later, "", 2)
	if err != nil {
		t.Fatal(err)
	}
	want := []store.ExpiredUpload{
		{Key: uploadA, Purpose: store.UploadPurposeReview, Attached: true},
		{Key: uploadB, Purpose: store.UploadPurposeReview},
	}
	if !slices.Equal(first, want) {
		t.Errorf("first page = %+v", first)
	}
	rest, err := repo.ExpiredUploads(ctx, later, uploadB, 10)
	if err != nil {
		t.Fatal(err)
	}
	want = []store.ExpiredUpload{
		{Key: uploadC, Purpose: store.UploadPurposeEvidence},
		{Key: uploadD, Purpose: store.UploadPurposeReview},
	}
	if !slices.Equal(rest, want) {
		t.Errorf("uploads of the erased account are still due = %+v", rest)
	}
	seedDispute(t, pool, "d-2", "other", "seller", "OPEN")
	exec(t, pool, `UPDATE disputes SET evidence_urls = $1 WHERE id = 'd-2'`, []string{uploadC})
	if held, err := repo.ExpiredUploads(ctx, later, uploadB, 1); err != nil || len(held) != 1 || !held[0].Attached {
		t.Errorf("evidence of a dispute = %+v, %v", held, err)
	}
	if err := repo.DeleteUpload(ctx, uploadC); err != nil {
		t.Fatal(err)
	}
	if n := countWhere(t, pool, "picture_uploads", "object_key = '"+uploadC+"'"); n != 0 {
		t.Errorf("swept grant left = %d", n)
	}
}
