package store_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/shop/shop/internal/shop"
	"github.com/buidangphuc/agora/contexts/shop/shop/internal/store"
)

func TestACreateNeverOutlivesTheErasure(t *testing.T) {
	s, pool := open(t)
	ctx := context.Background()
	const n = 20
	var wg sync.WaitGroup
	errs := make([]error, n+1)
	start := make(chan struct{})
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, _, errs[i] = s.Create(ctx, newShop("seller-1", ""))
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		<-start
		errs[n] = s.Erase(ctx, "event-1", "seller-1")
	}()
	close(start)
	wg.Wait()
	for i, err := range errs {
		if err != nil && !errors.Is(err, store.ErrOwnerErased) {
			t.Fatalf("call %d: %v", i, err)
		}
	}
	if errs[n] != nil {
		t.Fatalf("erase: %v", errs[n])
	}
	if got := count(t, pool, "shops"); got != 0 {
		t.Fatalf("shops = %d, want 0", got)
	}
	if _, _, err := s.Create(ctx, newShop("seller-1", "")); !errors.Is(err, store.ErrOwnerErased) {
		t.Errorf("later create = %v, want ErrOwnerErased", err)
	}
	called := false
	err := s.WithLiveOwner(ctx, "seller-1", func(context.Context) error { called = true; return nil })
	if !errors.Is(err, store.ErrOwnerErased) || called {
		t.Errorf("WithLiveOwner = %v, called %v", err, called)
	}
	if got := count(t, pool, "erased_owners WHERE owner_hash = 'seller-1'"); got != 0 {
		t.Error("the owner id is stored in clear")
	}
}

func TestAnErasureKeepsAnOpenImageDeletion(t *testing.T) {
	s, pool := open(t)
	ctx := context.Background()
	v, _, err := s.Create(ctx, newShop("seller-1", ""))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Erase(ctx, "event-1", "seller-1"); err != nil {
		t.Fatal(err)
	}
	if err := s.Erase(ctx, "event-1", "seller-1"); err != nil {
		t.Fatal(err)
	}
	if err := s.Erase(ctx, "event-2", "seller-without-a-shop"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetByID(ctx, v.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("shop after erasure = %v", err)
	}
	if got := count(t, pool, "outbox_events"); got != 2 {
		t.Errorf("outbox rows = %d, want a change and one erasure", got)
	}
	now := time.Now()
	due, err := s.DueImageDeletions(ctx, now, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(due) != 1 || due[0].ShopID != v.ID {
		t.Fatalf("due = %+v", due)
	}
	if wait := due[0].SecondPassAt.Sub(due[0].CreatedAt); wait != shop.UploadLinkTTL {
		t.Errorf("second pass after %v, want %v", wait, shop.UploadLinkTTL)
	}
	if err := s.RetryImageDeletion(ctx, v.ID, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if due, _ = s.DueImageDeletions(ctx, now, 10); len(due) != 0 {
		t.Errorf("due before the retry time = %+v", due)
	}
	due, _ = s.DueImageDeletions(ctx, now.Add(2*time.Minute), 10)
	if len(due) != 1 || due[0].Attempts != 1 {
		t.Fatalf("after a failure = %+v", due)
	}
	if err := s.ScheduleImageDeletion(ctx, v.ID, due[0].SecondPassAt); err != nil {
		t.Fatal(err)
	}
	if due, _ = s.DueImageDeletions(ctx, now.Add(2*time.Minute), 10); len(due) != 0 {
		t.Errorf("due before the second pass = %+v", due)
	}
	if err := s.DeleteImageDeletion(ctx, v.ID); err != nil {
		t.Fatal(err)
	}
	if got := count(t, pool, "image_deletions"); got != 0 {
		t.Errorf("image_deletions = %d, want 0", got)
	}
	if n, err := s.PurgeErasedOwners(ctx, now.Add(-time.Hour)); err != nil || n != 0 {
		t.Errorf("young hashes purged: %d, %v", n, err)
	}
	if n, err := s.PurgeErasedOwners(ctx, now.Add(time.Hour)); err != nil || n != 2 {
		t.Errorf("old hashes purged: %d, %v, want 2", n, err)
	}
	if n, err := s.PurgeProcessedEvents(ctx, now.Add(time.Hour)); err != nil || n != 2 {
		t.Errorf("processed events purged: %d, %v, want 2", n, err)
	}
}
