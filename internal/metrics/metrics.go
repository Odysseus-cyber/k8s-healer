package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"sigs.k8s.io/controller-runtime/pkg/metrics"
)

var (
	HealActionTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "k8s_healer_actions_total",
			Help: "Total number of healing action executed by k8s-healer",
		},
		[]string{"policy", "namespace", "fault_type", "action", "result"},
	)

	HealSkippedTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "k8s_healer_skipped_total",
			Help: "Total number of pods skipped due to rate limiting or circuit breaking",
		},
		[]string{"policy", "namespace", "reason"},
	)
)

func init() {
	metrics.Registry.MustRegister(
		HealActionTotal,
		HealSkippedTotal,
	)
}
