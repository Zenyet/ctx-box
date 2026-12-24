package main

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/prometheus/client_golang/prometheus"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

const (
	obsServiceName = "ctx-box"
	obsVersion     = "0.1.2"
)

var (
	obsTracer   trace.Tracer = trace.NewNoopTracerProvider().Tracer(obsServiceName)
	obsShutdown func(context.Context) error
	obsServer   *http.Server
	obsStarted  = time.Now()
	obsScans    atomic.Int64
	obsLogger   = slog.New(slog.NewTextHandler(os.Stderr, nil))
	obsLogFile  string
)

// Prometheus metrics. Labels stay low-cardinality: agent kind, result and
// phase only. Per-session values belong in traces, not labels.
var (
	metricScanRuns = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "ctxbox", Subsystem: "scan", Name: "runs_total",
		Help: "Scan runs by result.",
	}, []string{"status"})
	metricScanDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Namespace: "ctxbox", Subsystem: "scan", Name: "duration_seconds",
		Help: "Wall-clock duration of a scan.", Buckets: prometheus.DefBuckets,
	}, []string{"status"})
	metricScanSessions = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "ctxbox", Subsystem: "scan", Name: "sessions_total",
		Help: "Sessions parsed during scans, by agent.",
	}, []string{"agent"})
	metricScanErrors = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "ctxbox", Subsystem: "scan", Name: "errors_total",
		Help: "Scan errors by agent and phase.",
	}, []string{"agent", "phase"})
	metricScanRunning = prometheus.NewGauge(prometheus.GaugeOpts{
		Namespace: "ctxbox", Subsystem: "scan", Name: "running",
		Help: "Scans currently running.",
	})
	metricScanCacheHits = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "ctxbox", Subsystem: "scan", Name: "cache_hits_total",
		Help: "Sessions served from the scan cache, by agent.",
	}, []string{"agent"})
	metricScanCacheMisses = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "ctxbox", Subsystem: "scan", Name: "cache_misses_total",
		Help: "Sessions re-read during scans, by agent.",
	}, []string{"agent"})
	metricParseDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Namespace: "ctxbox", Subsystem: "session", Name: "parse_duration_seconds",
		Help: "Time to parse one session file.", Buckets: prometheus.DefBuckets,
	}, []string{"agent"})
	metricParseErrors = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "ctxbox", Subsystem: "session", Name: "parse_errors_total",
		Help: "Session files that failed to parse, by agent.",
	}, []string{"agent"})
	metricDetailDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Namespace: "ctxbox", Subsystem: "detail", Name: "duration_seconds",
		Help: "Time to read a session timeline.", Buckets: prometheus.DefBuckets,
	}, []string{"status"})
	metricDetailCacheHits = prometheus.NewCounter(prometheus.CounterOpts{
		Namespace: "ctxbox", Subsystem: "detail", Name: "cache_hits_total",
		Help: "Timelines served from the detail cache.",
	})
	metricDetailCacheMisses = prometheus.NewCounter(prometheus.CounterOpts{
		Namespace: "ctxbox", Subsystem: "detail", Name: "cache_misses_total",
		Help: "Timelines read from disk.",
	})
	metricSearchDuration = prometheus.NewHistogram(prometheus.HistogramOpts{
		Namespace: "ctxbox", Subsystem: "search", Name: "duration_seconds",
		Help: "Time to search cached prompts.", Buckets: prometheus.DefBuckets,
	})
	metricSearchHits = prometheus.NewCounter(prometheus.CounterOpts{
		Namespace: "ctxbox", Subsystem: "search", Name: "hits_total",
		Help: "Search hits returned.",
	})
	metricSourcesFound = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Namespace: "ctxbox", Subsystem: "sources", Name: "found",
		Help: "Whether an agent store was found on this machine.",
	}, []string{"agent"})
	metricSourceSessions = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Namespace: "ctxbox", Subsystem: "sources", Name: "sessions",
		Help: "Session files detected per agent.",
	}, []string{"agent"})
	metricSessionsIndexed = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Namespace: "ctxbox", Subsystem: "library", Name: "sessions_indexed",
		Help: "Sessions in the current index, by agent.",
	}, []string{"agent"})
	metricDeleteTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "ctxbox", Subsystem: "session", Name: "delete_total",
		Help: "Session deletions by result.",
	}, []string{"status"})
	metricHTTPRequests = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "ctxbox", Subsystem: "obs", Name: "http_requests_total",
		Help: "Requests served by the observability endpoint.",
	}, []string{"path", "code"})
	metricHTTPDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Namespace: "ctxbox", Subsystem: "obs", Name: "http_request_duration_seconds",
		Help: "Latency of the observability endpoint.", Buckets: prometheus.DefBuckets,
	}, []string{"path"})
)

func init() {
	prometheus.MustRegister(
		metricScanRuns, metricScanDuration, metricScanSessions, metricScanErrors,
		metricScanRunning, metricScanCacheHits, metricScanCacheMisses,
		metricParseDuration, metricParseErrors, metricDetailDuration,
		metricDetailCacheHits, metricDetailCacheMisses, metricSearchDuration,
		metricSearchHits, metricSourcesFound, metricSourceSessions,
		metricSessionsIndexed, metricDeleteTotal, metricHTTPRequests,
		metricHTTPDuration,
	)
	// Expose zero values from startup so dashboards and alerts have a
	// series before the first scan.
	for _, status := range []string{"ok", "error"} {
		metricScanRuns.WithLabelValues(status)
		metricScanDuration.WithLabelValues(status)
		metricDetailDuration.WithLabelValues(status)
		metricDeleteTotal.WithLabelValues(status)
	}
	for _, a := range agents {
		metricScanSessions.WithLabelValues(a.Kind)
		metricScanCacheHits.WithLabelValues(a.Kind)
		metricScanCacheMisses.WithLabelValues(a.Kind)
		metricScanErrors.WithLabelValues(a.Kind, "parse")
		metricScanErrors.WithLabelValues(a.Kind, "list")
		metricParseDuration.WithLabelValues(a.Kind)
		metricParseErrors.WithLabelValues(a.Kind)
		metricSourcesFound.WithLabelValues(a.Kind)
		metricSourceSessions.WithLabelValues(a.Kind)
		metricSessionsIndexed.WithLabelValues(a.Kind)
	}
}

// InitObservability starts the local metrics/pprof endpoint, the structured
// logger and, when configured, the OTLP trace exporter.
func InitObservability(ctx context.Context) {
	setupLogger()
	if addr := obsAddr(); addr != "" {
		obsServer = startObsHTTP(addr)
	}
	if tracesEnabled() {
		shutdown, err := initTracing(ctx)
		if err != nil {
			obsWarn(ctx, "trace exporter disabled", "error", err)
		} else {
			obsShutdown = shutdown
		}
	}
	obsInfo(ctx, "observability ready",
		"metrics_addr", obsAddr(),
		"traces", tracesEnabled(),
		"log_file", obsLogFile,
	)
}

// ShutdownObservability flushes spans and stops the local endpoint.
func ShutdownObservability(ctx context.Context) {
	if obsServer != nil {
		sctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		_ = obsServer.Shutdown(sctx)
		cancel()
	}
	if obsShutdown != nil {
		sctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		if err := obsShutdown(sctx); err != nil {
			obsWarn(ctx, "trace exporter shutdown", "error", err)
		}
		cancel()
	}
}

func boolFloat(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

func setupLogger() {
	writers := []io.Writer{os.Stderr}
	if path := obsLogPath(); path != "" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err == nil {
			if f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
				writers = append(writers, f)
				obsLogFile = path
			}
		}
	}
	obsLogger = slog.New(slog.NewJSONHandler(io.MultiWriter(writers...), &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	slog.SetDefault(obsLogger)
}

func obsLogPath() string {
	if p := strings.TrimSpace(os.Getenv("CTX_BOX_LOG_FILE")); p != "" {
		return p
	}
	if dir, err := mygo.App.Path(mygo.PathLogs); err == nil && dir != "" {
		return filepath.Join(dir, "ctx-box.log")
	}
	return ""
}

func obsAddr() string {
	addr := strings.TrimSpace(os.Getenv("CTX_BOX_METRICS_ADDR"))
	switch addr {
	case "off", "none", "disabled":
		return ""
	case "":
		return "127.0.0.1:9464"
	}
	return addr
}

func tracesEnabled() bool {
	if v := strings.TrimSpace(os.Getenv("CTX_BOX_TRACES")); v != "" {
		switch strings.ToLower(v) {
		case "0", "false", "off", "no":
			return false
		case "1", "true", "on", "yes":
			return true
		}
	}
	return strings.TrimSpace(os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT")) != "" ||
		strings.TrimSpace(os.Getenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT")) != ""
}

func initTracing(ctx context.Context) (func(context.Context) error, error) {
	exporter, err := otlptracehttp.New(ctx)
	if err != nil {
		return nil, err
	}
	ratio := 1.0
	if v := strings.TrimSpace(os.Getenv("OTEL_TRACES_SAMPLER_ARG")); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil && f >= 0 && f <= 1 {
			ratio = f
		}
	}
	res := resource.NewSchemaless(
		attribute.String("service.name", obsServiceName),
		attribute.String("service.version", obsVersion),
		attribute.String("deployment.environment", "local"),
	)
	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter),
		sdktrace.WithResource(res),
		sdktrace.WithSampler(sdktrace.ParentBased(sdktrace.TraceIDRatioBased(ratio))),
	)
	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.TraceContext{})
	obsTracer = tp.Tracer(obsServiceName)
	return tp.Shutdown, nil
}

// startSpan starts a span; a no-op tracer is used until OTLP is enabled.
func startSpan(ctx context.Context, name string, attrs ...attribute.KeyValue) (context.Context, trace.Span) {
	if ctx == nil {
		ctx = context.Background()
	}
	return obsTracer.Start(ctx, name, trace.WithAttributes(attrs...))
}

func endSpan(span trace.Span, err error) {
	if span == nil {
		return
	}
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
	}
	span.End()
}

func traceFields(ctx context.Context) []any {
	sc := trace.SpanContextFromContext(ctx)
	if !sc.IsValid() {
		return nil
	}
	return []any{"trace_id", sc.TraceID().String(), "span_id", sc.SpanID().String()}
}

func obsInfo(ctx context.Context, msg string, args ...any) {
	obsLogger.Log(ctx, slog.LevelInfo, msg, append(traceFields(ctx), args...)...)
}

func obsWarn(ctx context.Context, msg string, args ...any) {
	obsLogger.Log(ctx, slog.LevelWarn, msg, append(traceFields(ctx), args...)...)
}

func obsError(ctx context.Context, msg string, args ...any) {
	obsLogger.Log(ctx, slog.LevelError, msg, append(traceFields(ctx), args...)...)
}
