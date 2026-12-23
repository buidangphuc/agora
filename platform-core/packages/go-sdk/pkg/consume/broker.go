package consume

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"sync"
	"time"

	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/kafkax"
)

const (
	fetchErrorWindow   = 30 * time.Second
	unknownTopicWindow = 20 * time.Second
	writeAlertAfter    = 10
)

func unknownTopic(err error) bool {
	return errors.Is(err, kerr.UnknownTopicOrPartition) || errors.Is(err, kerr.UnknownTopicID)
}

func transientBrokerError(err error) bool {
	if errors.Is(err, kgo.ErrClientClosed) {
		return false
	}
	if kerr.IsRetriable(err) || kgo.IsRetryableBrokerErr(err) {
		return true
	}
	if _, ok := errors.AsType[net.Error](err); ok {
		return true
	}
	if _, ok := errors.AsType[*kgo.ErrFirstReadEOF](err); ok {
		return true
	}
	for _, t := range []error{context.DeadlineExceeded, kgo.ErrRecordTimeout, kgo.ErrRecordRetries, kgo.ErrMaxBuffered} {
		if errors.Is(err, t) {
			return true
		}
	}
	return false
}

type brokerRetry struct {
	log           *slog.Logger
	base, ceiling time.Duration
	clock         clock
	state         *brokerState
}

func (r brokerRetry) do(ctx context.Context, what string, call func() error, attrs ...any) error {
	for attempt := 1; ; attempt++ {
		err := call()
		r.state.write(what, err)
		if err == nil || !transientBrokerError(err) {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		delay := backoff(r.base, r.ceiling, attempt)
		level := slog.LevelWarn
		if attempt > writeAlertAfter {
			level = slog.LevelError
		}
		r.log.Log(ctx, level, "consume: broker write failed; will retry",
			append([]any{"operation", what, "attempt", attempt, "retry_in", delay, "err", err}, attrs...)...)
		if !r.clock.sleep(ctx, delay) {
			return ctx.Err()
		}
	}
}

func (r brokerRetry) commit(ctx context.Context, done handled, c groupClient) error {
	var unknownSince time.Time
	return r.do(ctx, "commit offsets", func() error {
		err := commitFetch(ctx, r.log, done, c)
		if !unknownTopic(err) {
			unknownSince = time.Time{}
			return err
		}
		now := r.clock.now()
		if unknownSince.IsZero() {
			unknownSince = now
		}
		if now.Sub(unknownSince) < unknownTopicWindow {
			return err
		}
		r.log.ErrorContext(ctx, "consume: commit dropped; its topic does not exist", "err", err)
		return nil
	})
}

type brokerState struct {
	mu       sync.Mutex
	writeErr error
	fetchErr error
	fetchAt  time.Time
}

func (s *brokerState) write(what string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.writeErr = nil
	if err != nil {
		s.writeErr = fmt.Errorf("consume: %s: %w", what, err)
	}
}

func (s *brokerState) fetched(fetches kgo.Fetches, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fetchErr = nil
	for _, fe := range fetches.Errors() {
		if !lostGeneration(fe.Err) {
			s.fetchErr, s.fetchAt = fmt.Errorf("consume: fetch %s[%d]: %w", fe.Topic, fe.Partition, fe.Err), now
		}
	}
}

func (s *brokerState) check(ctx context.Context, client groupClient, now time.Time) error {
	s.mu.Lock()
	err := s.writeErr
	if err == nil && now.Sub(s.fetchAt) < fetchErrorWindow {
		err = s.fetchErr
	}
	s.mu.Unlock()
	if err != nil {
		return err
	}
	return kafkax.Checker(client)(ctx)
}
