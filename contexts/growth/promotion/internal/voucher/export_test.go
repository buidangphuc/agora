package voucher

import "time"

func (s *Service) SetClock(now func() time.Time) { s.nowFn = now }
