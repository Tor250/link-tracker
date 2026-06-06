package telemetry

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/prometheus/client_golang/prometheus/push"
)

var defaultDurationBuckets = []float64{1, 5, 10, 25, 50, 100, 250, 500, 1000, 2500, 5000, 10000}

const unknownMetricLabel = "unknown"

type baseMetrics struct {
	registry *prometheus.Registry
	pushURL  string
	jobName  string
	instance string
}

func newBaseMetrics(jobName, pushURL string) baseMetrics {
	registry := prometheus.NewRegistry()
	registry.MustRegister(collectors.NewGoCollector())
	registry.MustRegister(collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))

	instance, err := os.Hostname()
	if err != nil || strings.TrimSpace(instance) == "" {
		instance = "local"
	}

	return baseMetrics{
		registry: registry,
		pushURL:  strings.TrimSpace(pushURL),
		jobName:  strings.TrimSpace(jobName),
		instance: instance,
	}
}

func (m baseMetrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.registry, promhttp.HandlerOpts{})
}

func (m baseMetrics) HasPushGateway() bool {
	return m.pushURL != "" && m.jobName != ""
}

func (m baseMetrics) Push(ctx context.Context) error {
	if m.pushURL == "" || m.jobName == "" {
		return nil
	}
	if ctx != nil {
		select {
		case <-ctx.Done():
			return fmt.Errorf("push metrics canceled: %w", ctx.Err())
		default:
		}
	}

	pusher := push.New(m.pushURL, m.jobName).
		Gatherer(m.registry).
		Grouping("instance", m.instance)

	if err := pusher.Push(); err != nil {
		return fmt.Errorf("push metrics: %w", err)
	}
	return nil
}

func newHistogramVec(registry *prometheus.Registry, name, help string, labelNames ...string) *prometheus.HistogramVec {
	vec := prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    name,
		Help:    help,
		Buckets: defaultDurationBuckets,
	}, labelNames)
	registry.MustRegister(vec)
	return vec
}

func newCounterVec(registry *prometheus.Registry, name, help string, labelNames ...string) *prometheus.CounterVec {
	vec := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: name,
		Help: help,
	}, labelNames)
	registry.MustRegister(vec)
	return vec
}

func newGaugeVec(registry *prometheus.Registry, name, help string, labelNames ...string) *prometheus.GaugeVec {
	vec := prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: name,
		Help: help,
	}, labelNames)
	registry.MustRegister(vec)
	return vec
}

func observeMilliseconds(obs prometheus.Observer, duration time.Duration) {
	obs.Observe(float64(duration.Milliseconds()))
}

func normalizeMetricLabel(value string) string {
	label := strings.TrimSpace(strings.ToLower(value))
	if label == "" {
		return unknownMetricLabel
	}
	return label
}

// TrackedSourceFromURL нормализует домен ссылки для gauge links_on_track_total.
func TrackedSourceFromURL(rawURL string) string {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return unknownMetricLabel
	}

	switch strings.ToLower(strings.TrimSpace(u.Host)) {
	case "github.com", "www.github.com":
		return "github"
	case "stackoverflow.com", "www.stackoverflow.com":
		return "stackoverflow"
	default:
		return unknownMetricLabel
	}
}

func durationScope(scope, scopeType string) (string, string) {
	return normalizeMetricLabel(scope), normalizeMetricLabel(scopeType)
}

func codeLabel(code int) string {
	if code <= 0 {
		return "0"
	}
	return strconv.Itoa(code)
}

// ScrapperMetrics собирает метрики Scrapper-сервиса.
type ScrapperMetrics struct {
	baseMetrics

	apiRequests     *prometheus.CounterVec
	requestDuration *prometheus.HistogramVec
	linksOnTrack    *prometheus.GaugeVec
}

func NewScrapperMetrics(pushURL string) *ScrapperMetrics {
	base := newBaseMetrics("scrapper", pushURL)
	return &ScrapperMetrics{
		baseMetrics: base,
		apiRequests: newCounterVec(base.registry,
			"api_requests_total",
			"Total number of Scrapper API requests",
			"source", "code",
		),
		requestDuration: newHistogramVec(base.registry,
			"request_duration_ms_total",
			"Duration of Scrapper operations in milliseconds",
			"scope", "scope_type",
		),
		linksOnTrack: newGaugeVec(base.registry,
			"links_on_track_total",
			"Active tracked links count by source",
			"tracked_source",
		),
	}
}

func (m *ScrapperMetrics) Handler() http.Handler {
	return m.baseMetrics.Handler()
}

func (m *ScrapperMetrics) Push(ctx context.Context) error {
	return m.baseMetrics.Push(ctx)
}

func (m *ScrapperMetrics) HasPushGateway() bool {
	return m != nil && m.baseMetrics.HasPushGateway()
}

func (m *ScrapperMetrics) ObserveAPIRequest(source string, code int, duration time.Duration) {
	if m == nil {
		return
	}
	m.apiRequests.WithLabelValues(normalizeMetricLabel(source), codeLabel(code)).Inc()
	observeMilliseconds(m.requestDuration.WithLabelValues("api", normalizeMetricLabel(source)), duration)
}

func (m *ScrapperMetrics) ObserveDuration(scope, scopeType string, duration time.Duration) {
	if m == nil {
		return
	}
	scope, scopeType = durationScope(scope, scopeType)
	observeMilliseconds(m.requestDuration.WithLabelValues(scope, scopeType), duration)
}

func (m *ScrapperMetrics) AddLinksOnTrack(trackedSource string, delta float64) {
	if m == nil {
		return
	}
	m.linksOnTrack.WithLabelValues(normalizeMetricLabel(trackedSource)).Add(delta)
}

// BotMetrics собирает метрики Bot-приложения.
type BotMetrics struct {
	baseMetrics

	commandRequests  *prometheus.CounterVec
	commandDuration  *prometheus.HistogramVec
	sentNotification prometheus.Counter
}

func NewBotMetrics(pushURL string) *BotMetrics {
	base := newBaseMetrics("bot", pushURL)
	sentNotification := prometheus.NewCounter(prometheus.CounterOpts{
		Name: "sent_notification_total",
		Help: "Total number of notifications sent to Telegram",
	})
	base.registry.MustRegister(sentNotification)

	return &BotMetrics{
		baseMetrics: base,
		commandRequests: newCounterVec(base.registry,
			"command_requests_total",
			"Total number of processed bot commands",
			"command",
		),
		commandDuration: newHistogramVec(base.registry,
			"command_duration_ms_total",
			"Duration of bot command handling in milliseconds",
			"scope", "scope_type",
		),
		sentNotification: sentNotification,
	}
}

func (m *BotMetrics) Handler() http.Handler {
	return m.baseMetrics.Handler()
}

func (m *BotMetrics) Push(ctx context.Context) error {
	return m.baseMetrics.Push(ctx)
}

func (m *BotMetrics) HasPushGateway() bool {
	return m != nil && m.baseMetrics.HasPushGateway()
}

func (m *BotMetrics) ObserveCommand(command string, duration time.Duration) {
	if m == nil {
		return
	}
	cmd := normalizeMetricLabel(strings.TrimPrefix(command, "/"))
	m.commandRequests.WithLabelValues(cmd).Inc()
	observeMilliseconds(m.commandDuration.WithLabelValues("bot", cmd), duration)
}

func (m *BotMetrics) IncSentNotification() {
	if m == nil {
		return
	}
	m.sentNotification.Inc()
}
