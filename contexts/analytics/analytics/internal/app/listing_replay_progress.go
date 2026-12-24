package app

import (
	"context"
	"fmt"
	"sync"
	"time"
)

const (
	replayQuietLimit      = 20 * time.Second
	replayAssignmentLimit = 2 * time.Minute
)

type replayPartition struct {
	last, end int64
}

type replayProgress struct {
	now  func() time.Time
	open map[int32]replayPartition

	mu           sync.Mutex
	assigned     map[int32]bool
	waitingSince time.Time
	activeAt     time.Time
}

func newReplayProgress(now func() time.Time) *replayProgress {
	return &replayProgress{now: now, open: map[int32]replayPartition{}, assigned: map[int32]bool{}, waitingSince: now()}
}

func (p *replayProgress) track(ends map[int32]int64) {
	for part, end := range ends {
		p.open[part] = replayPartition{last: -1, end: end}
	}
}

func (p *replayProgress) assign(parts []int32) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, part := range parts {
		p.assigned[part] = true
	}
	p.activeAt = p.now()
}

func (p *replayProgress) revoke(parts []int32) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, part := range parts {
		delete(p.assigned, part)
	}
	p.waitingSince = p.now()
}

func (p *replayProgress) active() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.activeAt = p.now()
}

func (p *replayProgress) see(part int32, offset int64) bool {
	state, open := p.open[part]
	if !open {
		return false
	}
	if offset+1 >= state.end {
		delete(p.open, part)
		return offset < state.end
	}
	state.last = offset
	p.open[part] = state
	return true
}

func (p *replayProgress) ended(ctx context.Context, lookup func(context.Context) error) (bool, error) {
	if quiet, err := p.quiet(); err != nil || !quiet {
		return false, err
	}
	if err := lookup(ctx); err != nil {
		return false, err
	}
	return true, nil
}

func (p *replayProgress) quiet() (bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.now()
	for part := range p.open {
		if p.assigned[part] {
			continue
		}
		if now.Sub(p.waitingSince) >= replayAssignmentLimit {
			return false, fmt.Errorf("no assignment of partition %d within %s", part, replayAssignmentLimit)
		}
		return false, nil
	}
	return now.Sub(p.activeAt) >= replayQuietLimit, nil
}
