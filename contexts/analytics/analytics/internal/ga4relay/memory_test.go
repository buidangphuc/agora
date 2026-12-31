package ga4relay

import (
	"context"
	"sync"
	"time"
)

type ledgerEntry struct {
	state   relayState
	claimed time.Time
	expires time.Time
}

type memoryLedger struct {
	mu  sync.Mutex
	now func() time.Time
	m   map[string]ledgerEntry
}

func NewMemoryLedger(now func() time.Time) Ledger {
	return &memoryLedger{now: now, m: map[string]ledgerEntry{}}
}

func (l *memoryLedger) live(orderID string) (ledgerEntry, bool) {
	e, ok := l.m[orderID]
	if !ok {
		return ledgerEntry{}, false
	}
	if !l.now().Before(e.expires) {
		delete(l.m, orderID)
		return ledgerEntry{}, false
	}
	return e, true
}

func (l *memoryLedger) state(orderID string) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	e, ok := l.live(orderID)
	if !ok {
		return ""
	}
	return string(e.state)
}

func (l *memoryLedger) Sent(_ context.Context, orderID string) (bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	e, ok := l.live(orderID)
	return ok && e.state == stateSent, nil
}

func (l *memoryLedger) Claim(_ context.Context, orderID string) (bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, ok := l.live(orderID); ok {
		return false, nil
	}
	now := l.now()
	l.m[orderID] = ledgerEntry{state: stateClaimed, claimed: now, expires: now.Add(ledgerTTL)}
	return true, nil
}

func (l *memoryLedger) Release(_ context.Context, orderID string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if e, ok := l.m[orderID]; ok && e.state == stateClaimed {
		delete(l.m, orderID)
	}
	return nil
}

func (l *memoryLedger) StuckClaims(_ context.Context, olderThan time.Duration) (int64, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	var n int64
	now := l.now()
	for _, e := range l.m {
		if e.state == stateClaimed && now.Before(e.expires) && e.claimed.Before(now.Add(-olderThan)) {
			n++
		}
	}
	return n, nil
}

func (l *memoryLedger) MarkSent(_ context.Context, orderID string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	e, ok := l.m[orderID]
	if !ok {
		e = ledgerEntry{claimed: now}
	}
	e.state = stateSent
	e.expires = now.Add(ledgerTTL)
	l.m[orderID] = e
	return nil
}

func (l *memoryLedger) Purge(_ context.Context) (int64, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	var n int64
	now := l.now()
	for k, e := range l.m {
		if !now.Before(e.expires) {
			delete(l.m, k)
			n++
		}
	}
	return n, nil
}

type memEntry struct {
	clientID string
	expires  time.Time
}

type memoryMappingStore struct {
	mu     sync.Mutex
	now    func() time.Time
	m      map[string]memEntry
	erased map[string]bool
}

func NewMemoryMappingStore(now func() time.Time) MappingStore {
	return &memoryMappingStore{now: now, m: map[string]memEntry{}, erased: map[string]bool{}}
}

func (s *memoryMappingStore) Get(_ context.Context, buyerID string) (string, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.m[buyerID]
	if !ok {
		return "", false, nil
	}
	if !s.now().Before(e.expires) {
		delete(s.m, buyerID)
		return "", false, nil
	}
	return e.clientID, true, nil
}

func (s *memoryMappingStore) Put(_ context.Context, buyerID, clientID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.erased[buyerID] {
		return nil
	}
	s.m[buyerID] = memEntry{clientID: clientID, expires: s.now().Add(mappingTTL)}
	return nil
}

func (s *memoryMappingStore) Delete(_ context.Context, buyerID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.m, buyerID)
	return nil
}

func (s *memoryMappingStore) Erase(_ context.Context, buyerID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.erased[buyerID] = true
	delete(s.m, buyerID)
	return nil
}

func (s *memoryMappingStore) Purge(_ context.Context) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var n int64
	now := s.now()
	for k, e := range s.m {
		if !now.Before(e.expires) {
			delete(s.m, k)
			n++
		}
	}
	return n, nil
}
