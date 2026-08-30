package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kaze-kaze/media-exporter/internal/config"
	"github.com/kaze-kaze/media-exporter/internal/probe"
	"github.com/kaze-kaze/media-exporter/internal/runner"
)

type fakeSource struct {
	snapshot runner.Snapshot
	running  bool
}

func (f *fakeSource) Snapshot() runner.Snapshot { return f.snapshot }
func (f *fakeSource) Running() bool             { return f.running }

func TestAllowlistIgnoresForwardedHeaders(t *testing.T) {
	source := &fakeSource{}
	cfg := config.Default()
	cfg.Allowlist = []string{"192.0.2.0/24"}
	srv, err := New(cfg, source, BuildInfo{}, nil)
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "http://example/metrics", nil)
	req.RemoteAddr = "198.51.100.10:1234"
	req.Header.Set("X-Forwarded-For", "192.0.2.10")
	res := httptest.NewRecorder()
	srv.Handler.ServeHTTP(res, req)
	if res.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", res.Code)
	}
}

func TestReadyAndMetrics(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	source := &fakeSource{snapshot: runner.Snapshot{
		StartedAt:   now.Add(-time.Second),
		CompletedAt: now,
		Duration:    time.Second,
		Geo:         []runner.GeoStatus{{IPVersion: "4", Available: true, Country: "US", Group: "north-america", Source: "test"}},
		Results: []probe.Result{{
			Service: "netflix", Name: "Netflix", ProbeGroup: "global", IPVersion: "4", State: probe.StateUnlocked, Region: "us", Duration: 250 * time.Millisecond, Timestamp: now,
		}},
	}}
	cfg := config.Default()
	srv, err := New(cfg, source, BuildInfo{Version: "test", Commit: "abc"}, nil)
	if err != nil {
		t.Fatal(err)
	}

	for _, tt := range []struct {
		path  string
		wants []string
	}{
		{path: "/-/ready", wants: []string{"ready\n"}},
		{path: "/metrics", wants: []string{
			`media_exporter_probe_result{service="netflix",name="Netflix",probe_group="global",ip_version="4",state="unlocked",region="us"} 1`,
			`media_exporter_probe_success{service="netflix",name="Netflix",probe_group="global",ip_version="4"} 1`,
			`media_exporter_probe_duration_seconds{service="netflix",name="Netflix",probe_group="global",ip_version="4"} 0.25`,
			`media_exporter_probe_timestamp_seconds{service="netflix",name="Netflix",probe_group="global",ip_version="4"} 1700000000`,
		}},
	} {
		req := httptest.NewRequest(http.MethodGet, "http://example"+tt.path, nil)
		req.RemoteAddr = "127.0.0.1:1234"
		res := httptest.NewRecorder()
		srv.Handler.ServeHTTP(res, req)
		if res.Code != http.StatusOK {
			t.Fatalf("%s: status=%d body=%q", tt.path, res.Code, res.Body.String())
		}
		for _, want := range tt.wants {
			if !strings.Contains(res.Body.String(), want) {
				t.Fatalf("%s: body=%q, want substring %q", tt.path, res.Body.String(), want)
			}
		}
	}
}

func TestReadyBeforeFirstCycle(t *testing.T) {
	cfg := config.Default()
	srv, err := New(cfg, &fakeSource{}, BuildInfo{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "http://example/-/ready", nil)
	req.RemoteAddr = "127.0.0.1:1234"
	res := httptest.NewRecorder()
	srv.Handler.ServeHTTP(res, req)
	if res.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", res.Code)
	}
}
