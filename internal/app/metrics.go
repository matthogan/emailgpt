package app

import "github.com/prometheus/client_golang/prometheus"

var (
	ScansTotal = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "emailgpt_scans_total",
		Help: "Total scanner cycles.",
	})
	RequestsIngestedTotal = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "emailgpt_requests_ingested_total",
		Help: "Total requests ingested.",
	})
)

func RegisterMetrics() {
	prometheus.MustRegister(ScansTotal, RequestsIngestedTotal)
}
