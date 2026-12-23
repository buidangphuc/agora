package rpc

import "github.com/buidangphuc/agora/contexts/analytics/analytics/internal/forecaststore"

func WithForecastStore(st *forecaststore.Store) Option { return func(h *Handler) { h.forecasts = st } }
