package server

import (
	"fmt"
	"log"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/kaze-kaze/media-exporter/internal/config"
	"github.com/kaze-kaze/media-exporter/internal/runner"
)

const prometheusContentType = "text/plain; version=0.0.4; charset=utf-8"

type Source interface {
	Snapshot() runner.Snapshot
	Running() bool
}

type BuildInfo struct {
	Version string
	Commit  string
}

func New(cfg config.Config, source Source, build BuildInfo, logger *log.Logger) (*http.Server, error) {
	prefixes, err := config.ParseAllowlist(cfg.Allowlist)
	if err != nil {
		return nil, err
	}
	if logger == nil {
		logger = log.Default()
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/metrics", getOnly(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", prometheusContentType)
		writeMetrics(w, source, build)
	}))
	mux.HandleFunc("/-/healthy", getOnly(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("healthy\n"))
	}))
	mux.HandleFunc("/-/ready", getOnly(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		if !source.Snapshot().Ready() {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte("not ready\n"))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ready\n"))
	}))

	handler := securityHeaders(allowlist(prefixes, mux))
	return &http.Server{
		Addr:              cfg.Listen,
		Handler:           handler,
		ErrorLog:          logger,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}, nil
}

func writeMetrics(w http.ResponseWriter, source Source, build BuildInfo) {
	snapshot := source.Snapshot()
	writeHelp(w, "media_exporter_build_info", "Build information for media-exporter.", "gauge")
	fmt.Fprintf(w, "media_exporter_build_info{version=%s,commit=%s} 1\n", quoteLabel(build.Version), quoteLabel(build.Commit))
	writeHelp(w, "media_exporter_ready", "Whether the first monitoring cycle has completed.", "gauge")
	writeGauge(w, "media_exporter_ready", boolFloat(snapshot.Ready()))
	writeHelp(w, "media_exporter_probe_cycle_running", "Whether a monitoring cycle is currently running.", "gauge")
	writeGauge(w, "media_exporter_probe_cycle_running", boolFloat(source.Running()))

	if snapshot.Ready() {
		writeHelp(w, "media_exporter_last_probe_timestamp_seconds", "Unix timestamp of the last completed monitoring cycle.", "gauge")
		writeGauge(w, "media_exporter_last_probe_timestamp_seconds", float64(snapshot.CompletedAt.Unix()))
		writeHelp(w, "media_exporter_last_probe_duration_seconds", "Duration of the last monitoring cycle.", "gauge")
		writeGauge(w, "media_exporter_last_probe_duration_seconds", snapshot.Duration.Seconds())
	}

	if !snapshot.PublicIPSince.IsZero() {
		writeHelp(w, "media_exporter_public_ip_since_timestamp_seconds", "Unix timestamp since when the current public IPv4 address has been seen.", "gauge")
		writeGauge(w, "media_exporter_public_ip_since_timestamp_seconds", float64(snapshot.PublicIPSince.Unix()))
		writeHelp(w, "media_exporter_public_ip_changes_total", "Public IPv4 address changes seen since the exporter started.", "counter")
		fmt.Fprintf(w, "media_exporter_public_ip_changes_total %d\n", snapshot.PublicIPChanges)
	}

	writeHelp(w, "media_exporter_ip_available", "Whether an IP family has direct outbound connectivity.", "gauge")
	writeHelp(w, "media_exporter_ip_info", "Detected outbound country and region group for an IP family.", "gauge")
	for _, status := range snapshot.Geo {
		fmt.Fprintf(w, "media_exporter_ip_available{ip_version=%s} %s\n", quoteLabel(status.IPVersion), formatFloat(boolFloat(status.Available)))
		if status.Country != "" {
			fmt.Fprintf(w, "media_exporter_ip_info{ip_version=%s,country=%s,region_group=%s,source=%s} 1\n",
				quoteLabel(status.IPVersion), quoteLabel(strings.ToLower(status.Country)), quoteLabel(status.Group), quoteLabel(status.Source))
		}
	}

	writeHelp(w, "media_exporter_probe_result", "Current result state for a streaming or AI service probe.", "gauge")
	writeHelp(w, "media_exporter_probe_success", "Whether the probe returned a definitive service status.", "gauge")
	writeHelp(w, "media_exporter_probe_duration_seconds", "Duration of the service probe.", "gauge")
	writeHelp(w, "media_exporter_probe_timestamp_seconds", "Unix timestamp when the service probe started.", "gauge")
	writeHelp(w, "media_exporter_probe_failure_streak", "Consecutive restricted, blocked, or banned results; inconclusive results neither add nor reset.", "gauge")
	for _, result := range snapshot.Results {
		common := "service=" + quoteLabel(result.Service) +
			",name=" + quoteLabel(result.Name) +
			",probe_group=" + quoteLabel(result.ProbeGroup) +
			",ip_version=" + quoteLabel(result.IPVersion)
		fmt.Fprintf(w, "media_exporter_probe_result{%s,state=%s,region=%s} 1\n", common, quoteLabel(string(result.State)), quoteLabel(result.Region))
		fmt.Fprintf(w, "media_exporter_probe_success{%s} %s\n", common, formatFloat(boolFloat(result.ProbeSucceeded())))
		fmt.Fprintf(w, "media_exporter_probe_duration_seconds{%s} %s\n", common, formatFloat(result.Duration.Seconds()))
		fmt.Fprintf(w, "media_exporter_probe_timestamp_seconds{%s} %d\n", common, result.Timestamp.Unix())
		fmt.Fprintf(w, "media_exporter_probe_failure_streak{%s} %d\n", common, result.FailureStreak)
	}
}

func allowlist(prefixes []netip.Prefix, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		addr, ok := remoteAddress(r.RemoteAddr)
		if !ok || !allowed(addr, prefixes) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func remoteAddress(value string) (netip.Addr, bool) {
	host, _, err := net.SplitHostPort(value)
	if err != nil {
		host = value
	}
	addr, err := netip.ParseAddr(strings.TrimSpace(host))
	if err != nil {
		return netip.Addr{}, false
	}
	return addr.WithZone("").Unmap(), true
}

func allowed(addr netip.Addr, prefixes []netip.Prefix) bool {
	for _, prefix := range prefixes {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}

func getOnly(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		next(w, r)
	}
}

func quoteLabel(value string) string {
	return strconv.Quote(strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, value))
}

func writeHelp(w http.ResponseWriter, name, help, metricType string) {
	fmt.Fprintf(w, "# HELP %s %s\n# TYPE %s %s\n", name, help, name, metricType)
}

func writeGauge(w http.ResponseWriter, name string, value float64) {
	fmt.Fprintf(w, "%s %s\n", name, formatFloat(value))
}

func boolFloat(value bool) float64 {
	if value {
		return 1
	}
	return 0
}

func formatFloat(value float64) string {
	return strconv.FormatFloat(value, 'g', -1, 64)
}
