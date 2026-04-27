package httpapi

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

type MetricsCollector struct {
	mu               sync.Mutex
	requests         map[string]int64
	latencyMillisSum map[string]float64
}

func NewMetricsCollector() *MetricsCollector {
	return &MetricsCollector{
		requests:         map[string]int64{},
		latencyMillisSum: map[string]float64{},
	}
}

func (m *MetricsCollector) Record(method string, route string, statusCode int, duration time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()

	key := metricKey(method, route, statusCode)
	m.requests[key]++
	m.latencyMillisSum[key] += float64(duration.Milliseconds())
}

func (m *MetricsCollector) RenderPrometheus() string {
	m.mu.Lock()
	defer m.mu.Unlock()

	keys := make([]string, 0, len(m.requests))
	for key := range m.requests {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	var builder strings.Builder
	builder.WriteString("# HELP http_requests_total Total HTTP requests.\n")
	builder.WriteString("# TYPE http_requests_total counter\n")
	for _, key := range keys {
		method, route, status := splitMetricKey(key)
		builder.WriteString(fmt.Sprintf(
			"http_requests_total{method=%q,route=%q,status=%q} %d\n",
			method, route, status, m.requests[key],
		))
	}

	builder.WriteString("# HELP http_request_duration_milliseconds_sum Sum of HTTP request durations.\n")
	builder.WriteString("# TYPE http_request_duration_milliseconds_sum counter\n")
	for _, key := range keys {
		method, route, status := splitMetricKey(key)
		builder.WriteString(fmt.Sprintf(
			"http_request_duration_milliseconds_sum{method=%q,route=%q,status=%q} %.0f\n",
			method, route, status, m.latencyMillisSum[key],
		))
	}

	return builder.String()
}

func metricKey(method string, route string, statusCode int) string {
	return fmt.Sprintf("%s|%s|%d", method, route, statusCode)
}

func splitMetricKey(value string) (string, string, string) {
	parts := strings.SplitN(value, "|", 3)
	if len(parts) != 3 {
		return "unknown", "unknown", "0"
	}
	return parts[0], parts[1], parts[2]
}

type statusWriter struct {
	http.ResponseWriter
	statusCode int
}

func (w *statusWriter) WriteHeader(statusCode int) {
	w.statusCode = statusCode
	w.ResponseWriter.WriteHeader(statusCode)
}
