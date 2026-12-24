package ga4import

import (
	"context"
	"time"
)

func (g *Importer) SetClock(now func() time.Time) { g.now = now }

func (g *Importer) SetDayLimit(d time.Duration) { g.dayLimit = d }

func (g *Importer) SetSource(src Source) {
	g.open = func(context.Context) (Source, func() error, error) {
		return src, func() error { return nil }, nil
	}
}
