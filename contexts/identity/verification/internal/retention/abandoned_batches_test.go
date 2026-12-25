package retention

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/identity/verification/internal/objects"
	"github.com/buidangphuc/agora/contexts/identity/verification/internal/store"
)

var (
	errStorage    = errors.New("storage refused")
	errStore      = errors.New("db down")
	errEndlessRun = errors.New("the sweep reads pages without end")
)

type fakeGrants struct {
	keys      []string
	used      map[string]bool
	deleteErr map[string]error
	failPage  int
	afterKeys []string
	cutoffs   []time.Time
	deleted   []string
}

func (f *fakeGrants) ListAbandonedGrants(_ context.Context, expiredBefore time.Time, afterKey string, limit int) ([]store.Grant, error) {
	f.afterKeys = append(f.afterKeys, afterKey)
	f.cutoffs = append(f.cutoffs, expiredBefore)
	if len(f.afterKeys) > 10 {
		return nil, errEndlessRun
	}
	if len(f.afterKeys) == f.failPage {
		return nil, errStore
	}
	var page []store.Grant
	for _, k := range f.keys {
		if k > afterKey && !slices.Contains(f.deleted, k) && len(page) < limit {
			page = append(page, store.Grant{ObjectKey: k})
		}
	}
	return page, nil
}

func (f *fakeGrants) DeleteAbandonedGrant(_ context.Context, key string) (bool, error) {
	if err := f.deleteErr[key]; err != nil {
		return false, err
	}
	if f.used[key] {
		return false, nil
	}
	f.deleted = append(f.deleted, key)
	return true, nil
}

type partlyFailingStore struct {
	*objects.Fake
	refused []string
}

func (s partlyFailingStore) Delete(ctx context.Context, key string) error {
	if slices.Contains(s.refused, key) {
		return errStorage
	}
	return s.Fake.Delete(ctx, key)
}

func TestAbandonedSweepReadsEveryBatchAndCountsOnlyDeletedRows(t *testing.T) {
	at := time.Date(2026, 11, 6, 3, 0, 0, 0, time.UTC)
	for name, tc := range map[string]struct {
		grants    fakeGrants
		refused   []string
		deleted   []string
		afterKeys []string
		errs      []error
	}{
		"every batch is read": {
			grants:    fakeGrants{keys: []string{"k1", "k2", "k3", "k4", "k5"}},
			deleted:   []string{"k1", "k2", "k3", "k4", "k5"},
			afterKeys: []string{"", "k2", "k4"},
		},
		"a full batch that storage refuses is passed": {
			grants:    fakeGrants{keys: []string{"k1", "k2", "k3", "k4"}},
			refused:   []string{"k1", "k2"},
			deleted:   []string{"k3", "k4"},
			afterKeys: []string{"", "k2", "k4"},
			errs:      []error{errStorage, errStorage},
		},
		"a grant used meanwhile is not counted": {
			grants:    fakeGrants{keys: []string{"k1", "k2"}, used: map[string]bool{"k1": true}},
			deleted:   []string{"k2"},
			afterKeys: []string{"", "k2"},
		},
		"a row that cannot be deleted does not stop the batch": {
			grants:    fakeGrants{keys: []string{"k1", "k2"}, deleteErr: map[string]error{"k1": errStore}},
			deleted:   []string{"k2"},
			afterKeys: []string{"", "k2"},
			errs:      []error{errStore},
		},
		"a failing second page keeps the first count": {
			grants:    fakeGrants{keys: []string{"k1", "k2", "k3"}, failPage: 2},
			deleted:   []string{"k1", "k2"},
			afterKeys: []string{"", "k2"},
			errs:      []error{errStore},
		},
	} {
		t.Run(name, func(t *testing.T) {
			objs := partlyFailingStore{Fake: objects.NewFake(), refused: tc.refused}
			for _, k := range tc.grants.keys {
				objs.Put(k, "image/jpeg", 100)
			}
			s := NewSweeper(nil, objs, Config{BatchSize: 2}, slog.New(slog.DiscardHandler))
			s.grants = &tc.grants

			n, errs := s.sweepAbandonedGrants(context.Background(), at)

			if n != len(tc.deleted) || !slices.Equal(tc.grants.deleted, tc.deleted) {
				t.Errorf("count = %d, rows deleted = %v; want %v", n, tc.grants.deleted, tc.deleted)
			}
			if !slices.Equal(errs, tc.errs) {
				t.Errorf("errors = %v, want %v", errs, tc.errs)
			}
			if !slices.Equal(tc.grants.afterKeys, tc.afterKeys) {
				t.Errorf("pages read after %q, want %q", tc.grants.afterKeys, tc.afterKeys)
			}
			for _, k := range tc.refused {
				if !objs.Has(k) {
					t.Errorf("object %s is gone although storage refused the delete", k)
				}
			}
			for _, c := range tc.grants.cutoffs {
				if !c.Equal(at.Add(-time.Hour)) {
					t.Errorf("cutoff = %v, want one hour before %v", c, at)
				}
			}
		})
	}
}
