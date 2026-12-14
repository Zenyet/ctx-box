package main

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/pprof"
	"runtime"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// obsMux is the local observability endpoint: Prometheus metrics, a health
// check and the Go pprof handlers. It is intentionally bound to loopback.
func obsMux() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.Handler())
	mux.HandleFunc("/healthz", obsHealth)
	mux.HandleFunc("/debug/pprof/", pprof.Index)
	mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("/debug/pprof/trace", pprof.Trace)
	return obsMiddleware(mux)
}

func startObsHTTP(addr string) *http.Server {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		obsWarn(context.Background(), "observability server disabled", "addr", addr, "error", err)
		return nil
	}
	srv := &http.Server{
		Handler:           obsMux(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			obsWarn(context.Background(), "observability server stopped", "addr", ln.Addr().String(), "error", err)
		}
	}()
	obsInfo(context.Background(), "observability server listening", "addr", ln.Addr().String())
	return srv
}

type healthResponse struct {
	Status        string  `json:"status"`
	Service       string  `json:"service"`
	Version       string  `json:"version"`
	GoVersion     string  `json:"goVersion"`
	UptimeSeconds float64 `json:"uptimeSeconds"`
	Goroutines    int     `json:"goroutines"`
	ScansRunning  int64   `json:"scansRunning"`
}

func obsHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(healthResponse{
		Status:        "ok",
		Service:       obsServiceName,
		Version:       obsVersion,
		GoVersion:     runtime.Version(),
		UptimeSeconds: time.Since(obsStarted).Seconds(),
		Goroutines:    runtime.NumGoroutine(),
		ScansRunning:  obsScans.Load(),
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	return r.ResponseWriter.Write(b)
}

func (r *statusRecorder) Flush() {
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func obsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		rec := &statusRecorder{ResponseWriter: w}
		next.ServeHTTP(rec, r)
		if rec.status == 0 {
			rec.status = http.StatusOK
		}
		path := r.URL.Path
		metricHTTPRequests.WithLabelValues(path, strconv.Itoa(rec.status)).Inc()
		metricHTTPDuration.WithLabelValues(path).Observe(time.Since(started).Seconds())
	})
}
