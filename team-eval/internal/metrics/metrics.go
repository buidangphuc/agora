package metrics

import (
	"net/http"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

type Metrics struct {
	reg              *prometheus.Registry
	passRate         *prometheus.GaugeVec
	labels           *prometheus.CounterVec
	erasureMalformed prometheus.Counter
}

func New() *Metrics {
	m := &Metrics{
		reg: prometheus.NewRegistry(),
		passRate: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "eval_l1_pass_rate", Help: "Latest L1 eval pass rate per feature.",
		}, []string{"feature"}),
		labels: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "eval_labels_total", Help: "Labels submitted by mode and source.",
		}, []string{"mode", "source"}),
		erasureMalformed: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "eval_erasure_malformed_total", Help: "Unreadable identity events or incomplete UserErased events, parked on the DLQ.",
		}),
	}
	m.reg.MustRegister(m.passRate, m.labels, m.erasureMalformed)
	return m
}

func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.reg, promhttp.HandlerOpts{})
}

func (m *Metrics) SetPassRate(feature string, passed, total int32) {
	if m == nil {
		return
	}
	if total <= 0 {
		m.passRate.DeleteLabelValues(feature)
		return
	}
	m.passRate.WithLabelValues(feature).Set(float64(passed) / float64(total))
}

func (m *Metrics) LabelSubmitted(mode, source string) {
	if m == nil {
		return
	}
	m.labels.WithLabelValues(mode, source).Inc()
}

func (m *Metrics) ErasureMalformed() {
	if m == nil {
		return
	}
	m.erasureMalformed.Inc()
}

func (m *Metrics) CounterFunc(name, help string, labels prometheus.Labels, fn func() float64) {
	if m == nil {
		return
	}
	m.reg.MustRegister(prometheus.NewCounterFunc(prometheus.CounterOpts{Name: name, Help: help, ConstLabels: labels}, fn))
}
