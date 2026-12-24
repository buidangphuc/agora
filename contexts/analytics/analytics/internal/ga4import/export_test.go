package ga4import

import "time"

func (g *Importer) SetClock(now func() time.Time) { g.now = now }
