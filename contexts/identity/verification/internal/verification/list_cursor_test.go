package verification_test

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/identity/verification/internal/store"
	"github.com/buidangphuc/agora/contexts/identity/verification/internal/store/storetest"
	"github.com/buidangphuc/agora/contexts/identity/verification/internal/verification"
)

func queueOf(t *testing.T, n int) *verification.VerificationService {
	t.Helper()
	repo := storetest.NewInMemoryKycRepo()
	for i := range n {
		sub := &store.Submission{ID: fmt.Sprintf("kyc_%d", i), UserID: fmt.Sprintf("u-%d", i), Status: store.StatusPending, CreatedAt: time.Unix(int64(i+1), 0)}
		if _, err := repo.Create(context.Background(), sub); err != nil {
			t.Fatal(err)
		}
	}
	return verification.NewVerificationService(repo)
}

func TestQueueCursorIsAcceptedOnlyInTheIssuedForm(t *testing.T) {
	svc := queueOf(t, 1)
	enc := func(raw string) string { return base64.RawURLEncoding.EncodeToString([]byte(raw)) }
	valid := enc("1700000000000000000|kyc_1")
	for name, tc := range map[string]struct {
		cursor string
		want   error
	}{
		"issued form":      {valid, nil},
		"empty id":         {enc("123|"), verification.ErrInvalidCursor},
		"time not numeric": {enc("abc|kyc_1"), verification.ErrInvalidCursor},
		"no separator":     {enc("123"), verification.ErrInvalidCursor},
		"trailing text":    {valid + "!!", verification.ErrInvalidCursor},
	} {
		page, err := svc.List(context.Background(), store.StatusPending, tc.cursor, 10)
		if !errors.Is(err, tc.want) || (page != nil) != (tc.want == nil) {
			t.Errorf("%s: List = %v, %v; want %v", name, page, err, tc.want)
		}
	}
}

func TestQueuePageThatEndsAtTheLastRowHasNoNextCursor(t *testing.T) {
	for rows, wantPages := range map[int]int{2: 1, 4: 2} {
		svc := queueOf(t, rows)
		cursor := ""
		for i := 1; i <= wantPages; i++ {
			page, err := svc.List(context.Background(), store.StatusPending, cursor, 2)
			if err != nil {
				t.Fatal(err)
			}
			if len(page.Submissions) != 2 || (page.NextCursor == "") != (i == wantPages) {
				t.Fatalf("%d rows, page %d of %d: %d rows, next cursor %q", rows, i, wantPages, len(page.Submissions), page.NextCursor)
			}
			cursor = page.NextCursor
		}
	}
}
