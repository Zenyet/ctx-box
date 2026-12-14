package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
)

func TestObservabilityEndpoint(t *testing.T) {
	srv := httptest.NewServer(obsMux())
	defer srv.Close()

	res, err := http.Get(srv.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("health status = %d", res.StatusCode)
	}
	var health healthResponse
	if err := json.NewDecoder(res.Body).Decode(&health); err != nil {
		t.Fatal(err)
	}
	if health.Status != "ok" || health.Service != obsServiceName {
		t.Fatalf("health = %+v", health)
	}

	metricScanRuns.WithLabelValues("ok").Inc()
	res, err = http.Get(srv.URL + "/metrics")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), "ctxbox_scan_runs_total") {
		t.Fatalf("metrics missing scan counter:\n%s", body)
	}

	res, err = http.Get(srv.URL + "/debug/pprof/")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("pprof status = %d", res.StatusCode)
	}
}

func TestMetricsAreRegistered(t *testing.T) {
	families, err := prometheus.DefaultGatherer.Gather()
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, f := range families {
		names[f.GetName()] = true
	}
	for _, want := range []string{
		"ctxbox_scan_runs_total",
		"ctxbox_scan_duration_seconds",
		"ctxbox_session_parse_duration_seconds",
		"ctxbox_detail_cache_hits_total",
		"ctxbox_search_duration_seconds",
		"ctxbox_library_sessions_indexed",
	} {
		if !names[want] {
			t.Errorf("metric %q is not registered", want)
		}
	}
}

func TestNoopSpan(t *testing.T) {
	ctx, span := startSpan(context.Background(), "test")
	if ctx == nil {
		t.Fatal("span context is nil")
	}
	endSpan(span, nil)
}
