package consume

import (
	"context"
	"fmt"
	"log/slog"
	"runtime/debug"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
)

// DefaultRetryBudget is how long a record or batch keeps being retried, counted
// from its first failure, when neither MaxAttempts nor RetryBudget is set.
const DefaultRetryBudget = 5 * time.Minute

const (
	stopPermanent = "permanent"
	stopAttempts  = "attempts"
	stopBudget    = "budget"
)

type retryPolicy struct {
	maxAttempts int
	budget      time.Duration
	base        time.Duration
	ceiling     time.Duration
}

func newRetryPolicy(maxAttempts int, budget, base, ceiling time.Duration) retryPolicy {
	if maxAttempts < 0 {
		maxAttempts = 0
	}
	if budget < 0 {
		budget = 0
	}
	if maxAttempts == 0 && budget == 0 {
		budget = DefaultRetryBudget
	}
	return retryPolicy{maxAttempts: maxAttempts, budget: budget, base: base, ceiling: ceiling}
}

func (p retryPolicy) next(attempt int, firstFailure, now time.Time) (time.Duration, string) {
	if p.maxAttempts > 0 && attempt >= p.maxAttempts {
		return 0, stopAttempts
	}
	d := backoff(p.base, p.ceiling, attempt)
	if p.budget > 0 && now.Sub(firstFailure)+d > p.budget {
		return 0, stopBudget
	}
	return d, ""
}

type clock struct {
	now   func() time.Time
	sleep func(context.Context, time.Duration) bool
}

func (c clock) orDefault() clock {
	if c.now == nil {
		c.now = time.Now
	}
	if c.sleep == nil {
		c.sleep = sleep
	}
	return c
}

func recoverHandler(ctx context.Context, log *slog.Logger, scrub keyScrubber, recs []*kgo.Record, call func() error) (err error) {
	defer func() {
		v := recover()
		if v == nil {
			return
		}
		msg := scrub.scrub(fmt.Sprintf("handler panic: %v", v), recs...)
		log.ErrorContext(ctx, "consume: handler panicked", "records", len(recs), "key_fps", scrub.fingerprints(recs...), "panic", msg, "stack", string(debug.Stack()))
		err = Permanent(scrubbedError(msg))
	}()
	return call()
}
