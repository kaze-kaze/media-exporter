//go:build go1.25

package runner

import (
	"bytes"
	"context"
	"errors"
	"log"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/kaze-kaze/media-exporter/internal/config"
	"github.com/kaze-kaze/media-exporter/internal/probe"
)

const (
	firstRetry  = 5 * time.Second
	secondRetry = 20 * time.Second
)

func retryConfig(recheck bool) config.Config {
	cfg := config.Default()
	cfg.RetryInconclusive = true
	cfg.RecheckFailures = recheck
	return cfg
}

func TestRetryInconclusive(t *testing.T) {
	const (
		unlocked     = probe.StateUnlocked
		blocked      = probe.StateBlocked
		timeout      = probe.StateTimeout
		networkError = probe.StateNetworkError
		parseError   = probe.StateParseError
		unexpected   = probe.StateUnexpected
		rateLimited  = probe.StateRateLimited
	)
	for _, tt := range []struct {
		name       string
		recheck    bool
		states     []probe.State
		wantState  probe.State
		wantStreak int
		wantCalls  []time.Duration
	}{
		{"conclusive is not retried", true, []probe.State{unlocked}, unlocked, 0, []time.Duration{0}},
		{"first retry answers", true, []probe.State{timeout, unlocked}, unlocked, 0, []time.Duration{0, firstRetry}},
		{"second retry answers", true, []probe.State{parseError, networkError, unlocked}, unlocked, 0, []time.Duration{0, firstRetry, secondRetry}},
		{"first result stays when no retry answers", true, []probe.State{timeout, parseError, unexpected}, timeout, 0, []time.Duration{0, firstRetry, secondRetry}},
		{"rate limiting is not retried", true, []probe.State{rateLimited}, rateLimited, 0, []time.Duration{0}},
		{"rate limiting on a retry ends it", true, []probe.State{timeout, rateLimited}, rateLimited, 0, []time.Duration{0, firstRetry}},
		// A retry is the first look at the service, so a failure still needs its recheck.
		{"failure on a retry is rechecked", true, []probe.State{timeout, blocked, blocked}, blocked, 2, []time.Duration{0, firstRetry, firstRetry}},
		{"failure on a retry, recheck unlocked", true, []probe.State{timeout, blocked, unlocked}, unlocked, 0, []time.Duration{0, firstRetry, firstRetry}},
		{"an inconclusive recheck is not retried", true, []probe.State{timeout, blocked, timeout}, blocked, 1, []time.Duration{0, firstRetry, firstRetry}},
		{"failure on a retry without rechecks", false, []probe.State{timeout, blocked}, blocked, 1, []time.Duration{0, firstRetry}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s := newScript(0, map[string][]probe.State{"4": tt.states})
				r := New(retryConfig(tt.recheck), []probe.Probe{s.probe("service")}, &watchDetector{families: "4"})
				got := r.RunOnce(context.Background()).Results[0]
				if got.State != tt.wantState || got.FailureStreak != tt.wantStreak {
					t.Errorf("state=%s streak=%d, want %s/%d", got.State, got.FailureStreak, tt.wantState, tt.wantStreak)
				}
				wantCalls(t, s, tt.wantCalls...)
			})
		})
	}
}

func TestRetryOffKeepsInconclusiveResults(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newScript(0, map[string][]probe.State{"4": {probe.StateTimeout, probe.StateUnlocked}})
		r := New(config.Default(), []probe.Probe{s.probe("service")}, &watchDetector{families: "4"})
		if got := r.RunOnce(context.Background()).Results[0].State; got != probe.StateTimeout {
			t.Errorf("state = %s, want timeout", got)
		}
		wantCalls(t, s, 0)
	})
}

func TestRetrySkipsUnsupportedAndConclusiveServices(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		flaky := newScript(time.Second, map[string][]probe.State{"4": {probe.StateTimeout, probe.StateUnlocked}})
		steady := newScript(time.Second, map[string][]probe.State{"4": {probe.StateUnlocked}, "6": {probe.StateUnlocked}})
		onlyIPv4 := flaky.probe("flaky")
		onlyIPv4.IPv6 = false
		r := New(retryConfig(false), []probe.Probe{onlyIPv4, steady.probe("steady")}, &watchDetector{families: "46"})
		snapshot := r.RunOnce(context.Background())
		wantCalls(t, steady, 0)
		wantCalls(t, flaky, 0, time.Second+firstRetry)
		if got := snapshot.Results[1]; got.IPVersion != "6" || got.State != probe.StateUnsupported {
			t.Errorf("unexpected IPv6 result: %+v", got)
		}
		if snapshot.Duration != 7*time.Second {
			t.Errorf("cycle took %s, want 7s", snapshot.Duration)
		}
	})
}

// Some services never answer clearly from some servers. They must not slow
// every cycle down, not even the one that follows a public IP change.
func TestRetryGivesUpOnLastingCases(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		states := make([]probe.State, 13)
		for index := range states {
			states[index] = probe.StateUnexpected
		}
		states = append(states, probe.StateUnlocked, probe.StateUnexpected)
		s := newScript(0, map[string][]probe.State{"4": states})
		detector := &watchDetector{families: "4", address: oldIP}
		r := New(retryConfig(true), []probe.Probe{s.probe("service")}, detector)
		r.cfg.WatchPublicIP = true

		calls := func() int {
			before := len(s.callTimes())
			r.RunOnce(context.Background())
			return len(s.callTimes()) - before
		}
		r.publicIPChanged(context.Background())
		var got []int
		for range 4 {
			got = append(got, calls())
		}
		detector.set(newIP)
		if !r.publicIPChanged(context.Background()) {
			t.Fatal("the address change was not seen")
		}
		for range 5 {
			got = append(got, calls())
		}
		// Three cycles with retries, then single probes until one is conclusive.
		if want := []int{3, 3, 3, 1, 1, 1, 1, 1, 3}; !reflect.DeepEqual(got, want) {
			t.Errorf("probes per cycle = %v, want %v", got, want)
		}
	})
}

// Retries run together, share one time limit, and never replace a result with
// the error of having been cut off.
func TestRetriesStopAtTheLimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cfg := retryConfig(true)
		cfg.Concurrency = 1
		var catalog []probe.Probe
		for _, id := range []string{"a", "b", "c", "d", "e", "f"} {
			first := true
			catalog = append(catalog, probe.Probe{ID: id, Groups: []string{"global"}, IPv4: true,
				Check: func(ctx context.Context, _ *probe.Client) probe.Outcome {
					if first {
						first = false
						return probe.Outcome{State: probe.StateParseError}
					}
					<-ctx.Done()
					return probe.Failure(ctx.Err())
				}})
		}
		snapshot := New(cfg, catalog, &watchDetector{families: "4"}).RunOnce(context.Background())
		if snapshot.Duration != time.Minute {
			t.Errorf("cycle took %s, want 1m", snapshot.Duration)
		}
		for _, result := range snapshot.Results {
			if result.State != probe.StateParseError {
				t.Errorf("%s: state = %s, want parse_error", result.Service, result.State)
			}
		}
	})
}

func TestPublicIPChangeDuringRetryPauseDiscardsTheCycle(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newScript(0, map[string][]probe.State{
			"4": {probe.StateUnlocked, probe.StateTimeout, probe.StateBlocked, probe.StateUnlocked},
		})
		detector := &watchDetector{families: "4", address: oldIP}
		cfg := retryConfig(false)
		cfg.WatchPublicIP = true
		r := start(t, cfg, s, detector)

		sleepUntil(s, 30*time.Minute+2*time.Second)
		before := r.Snapshot()
		detector.set(newIP)
		sleepUntil(s, 30*time.Minute+4*time.Second)
		if got := r.Snapshot(); !reflect.DeepEqual(got, before) {
			t.Errorf("published before the retry: %+v", got)
		}
		sleepUntil(s, 30*time.Minute+6*time.Second)
		wantCalls(t, s, 0, 30*time.Minute, 30*time.Minute+firstRetry, 30*time.Minute+firstRetry)
		wantPublicIP(t, r, s, 30*time.Minute+firstRetry, 1)
		if got := r.Snapshot().Results[0]; got.State != probe.StateUnlocked || got.FailureStreak != 0 {
			t.Errorf("state=%s streak=%d, want unlocked and 0", got.State, got.FailureStreak)
		}
	})
}

// Only published cycles count towards giving up on a service.
func TestDiscardedCycleIsNoLastingCase(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		states := make([]probe.State, 9)
		for index := range states {
			states[index] = probe.StateTimeout
		}
		s := newScript(0, map[string][]probe.State{"4": append(states, probe.StateTimeout, probe.StateUnlocked)})
		detector := &watchDetector{families: "4", address: oldIP}
		cfg := retryConfig(false)
		cfg.WatchPublicIP = true
		r := start(t, cfg, s, detector)

		// Two cycles without an answer, then a third that the change discards.
		sleepUntil(s, 61*time.Minute-time.Second)
		if got := len(s.callTimes()); got != 8 {
			t.Fatalf("%d probes before the change, want 8", got)
		}
		detector.set(newIP)
		sleepUntil(s, 62*time.Minute)
		if got := r.Snapshot().Results[0].State; got != probe.StateUnlocked {
			t.Errorf("state = %s, want unlocked from a retry on the new address", got)
		}
	})
}

func TestStopDuringRetryPause(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newScript(0, map[string][]probe.State{"4": {probe.StateUnlocked, probe.StateTimeout}})
		r := New(retryConfig(false), []probe.Probe{s.probe("service")}, &watchDetector{families: "4"})
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() { r.Run(ctx); close(done) }()

		sleepUntil(s, 30*time.Minute+2*time.Second)
		before := r.Snapshot()
		cancel()
		<-done
		if got := time.Since(s.epoch); got != 30*time.Minute+2*time.Second {
			t.Errorf("stopped after %s", got)
		}
		wantCalls(t, s, 0, 30*time.Minute)
		if got := r.Snapshot(); !reflect.DeepEqual(got, before) {
			t.Errorf("snapshot changed while stopping: %+v", got)
		}
	})
}

// The log says why a service was retried and how it ended, without the local
// address that Go puts into connection errors.
func TestRetriesAreLogged(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var output bytes.Buffer
		calls := 0
		item := probe.Probe{ID: "service", Groups: []string{"global"}, IPv4: true,
			Check: func(context.Context, *probe.Client) probe.Outcome {
				if calls++; calls == 1 {
					return probe.Failure(errors.New("read tcp 192.0.2.1:40000->198.51.100.7:443: connection reset by peer"))
				}
				return probe.Outcome{State: probe.StateUnlocked}
			}}
		r := New(retryConfig(false), []probe.Probe{item}, &watchDetector{families: "4"})
		r.LogTo(log.New(&output, "", 0))
		r.RunOnce(context.Background())
		want := "service IPv4: network_error (read tcp 198.51.100.7:443: connection reset by peer), retried: unlocked\n"
		if got := output.String(); got != want {
			t.Errorf("log = %q, want %q", got, want)
		}
		if strings.Contains(output.String(), oldIP) {
			t.Error("the local address was logged")
		}
	})
}
