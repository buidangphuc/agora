package metrics

import "net/http"

type Metrics struct{}

func New() *Metrics { return &Metrics{} }

func (*Metrics) Handler() http.Handler {
	return http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
}
