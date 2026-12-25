package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type replayClock struct{ t time.Time }

func (c *replayClock) now() time.Time { return c.t }

func (c *replayClock) advance(d time.Duration) { c.t = c.t.Add(d) }

type replayLookup struct {
	calls int
	err   error
}

func (l *replayLookup) do(context.Context) error {
	l.calls++
	return l.err
}

func newTestProgress(ends map[int32]int64) (*replayClock, *replayProgress) {
	c := &replayClock{t: time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)}
	p := newReplayProgress(c.now)
	p.track(ends)
	return c, p
}

func requireEnded(t *testing.T, p *replayProgress, l *replayLookup, want bool) {
	t.Helper()
	ended, err := p.ended(context.Background(), l.do)
	require.NoError(t, err)
	require.Equal(t, want, ended)
}

func TestReplayProgress_SilenceBeforeTheAssignmentIsNotTheEnd(t *testing.T) {
	c, p := newTestProgress(map[int32]int64{0: 5, 1: 5})
	l := &replayLookup{}
	c.advance(119 * time.Second)
	requireEnded(t, p, l, false)
	p.assign([]int32{0})
	c.advance(500 * time.Millisecond)
	requireEnded(t, p, l, false)
	assert.Zero(t, l.calls)

	c.advance(time.Second)
	_, err := p.ended(context.Background(), l.do)
	require.ErrorContains(t, err, "no assignment")
	assert.Zero(t, l.calls)
}

func TestReplayProgress_SilenceAfterTheAssignmentIsTheEnd(t *testing.T) {
	c, p := newTestProgress(map[int32]int64{0: 5, 1: 5})
	l := &replayLookup{}
	c.advance(time.Minute)
	p.assign([]int32{0, 1})
	c.advance(19 * time.Second)
	requireEnded(t, p, l, false)
	assert.True(t, p.see(0, 1))
	p.active()
	c.advance(19 * time.Second)
	requireEnded(t, p, l, false)
	assert.Zero(t, l.calls)

	c.advance(time.Second)
	requireEnded(t, p, l, true)
	assert.Equal(t, 1, l.calls)
	assert.Equal(t, map[int32]replayPartition{0: {last: 1, end: 5}, 1: {last: -1, end: 5}}, p.open)
}

func TestReplayProgress_AFailingLookupIsAnError(t *testing.T) {
	c, p := newTestProgress(map[int32]int64{0: 5})
	p.assign([]int32{0})
	c.advance(20 * time.Second)
	down := errors.New("broker down")
	ended, err := p.ended(context.Background(), (&replayLookup{err: down}).do)
	require.ErrorIs(t, err, down)
	assert.False(t, ended)
}

func TestReplayProgress_ARevokedPartitionWaitsForItsNextAssignment(t *testing.T) {
	c, p := newTestProgress(map[int32]int64{0: 5})
	l := &replayLookup{}
	p.assign([]int32{0})
	c.advance(10 * time.Minute)
	p.revoke([]int32{0})
	c.advance(time.Minute)
	requireEnded(t, p, l, false)
	p.assign([]int32{0})
	c.advance(19 * time.Second)
	requireEnded(t, p, l, false)
	c.advance(time.Second)
	requireEnded(t, p, l, true)
}

func TestReplayProgress_SeeClosesAPartitionAtItsEnd(t *testing.T) {
	_, p := newTestProgress(map[int32]int64{0: 3, 1: 3})
	assert.True(t, p.see(0, 1))
	assert.Len(t, p.open, 2)
	assert.True(t, p.see(0, 2))
	assert.Len(t, p.open, 1)
	assert.False(t, p.see(0, 3), "a record after the captured end is not applied")
	assert.False(t, p.see(1, 7), "a later record proves that the end is passed")
	assert.Empty(t, p.open)
}
