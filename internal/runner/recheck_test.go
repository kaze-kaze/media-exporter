//go:build go1.25

package runner

import (
	"context"
	"errors"
	"net/netip"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/kaze-kaze/media-exporter/internal/config"
	"github.com/kaze-kaze/media-exporter/internal/geo"
	"github.com/kaze-kaze/media-exporter/internal/probe"
)

const (
	oldIP = "192.0.2.1"
	newIP = "192.0.2.2"
)

// script answers each IP family with its states in order and repeats the last
// one. Every call takes delay.
type script struct {
	delay time.Duration

	mu     sync.Mutex
	states map[string][]probe.State
	calls  map[string][]time.Duration
	epoch  time.Time
}

func newScript(delay time.Duration, states map[string][]probe.State) *script {
	return &script{delay: delay, states: states, calls: make(map[string][]time.Duration), epoch: time.Now()}
}

func (s *script) probe(id string) probe.Probe {
	return probe.Probe{ID: id, Name: id, Groups: []string{"global"}, IPv4: true, IPv6: true, Check: s.check}
}

func (s *script) check(_ context.Context, client *probe.Client) probe.Outcome {
	s.mu.Lock()
	states := s.states[client.IPVersion]
	state := states[min(len(s.calls[client.IPVersion]), len(states)-1)]
	s.calls[client.IPVersion] = append(s.calls[client.IPVersion], time.Since(s.epoch))
	s.mu.Unlock()
	time.Sleep(s.delay)
	return probe.Outcome{State: state}
}

// callTimes lists when the IPv4 probe was called, counted from the start.
func (s *script) callTimes() []time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]time.Duration(nil), s.calls["4"]...)
}

// watchDetector reports direct connectivity for the given families and a public
// IPv4 address that tests can change. An empty address fails the lookup, which
// takes delay.
type watchDetector struct {
	families string
	delay    time.Duration

	mu      sync.Mutex
	address string
	lookups int
}

func (d *watchDetector) Detect(_ context.Context, ipVersion string) (geo.Result, error) {
	for _, family := range d.families {
		if string(family) == ipVersion {
			return geo.Result{Available: true, Country: "JP", Source: "test"}, nil
		}
	}
	return geo.Result{}, errors.New("unavailable")
}

func (d *watchDetector) PublicIPv4(ctx context.Context) (netip.Addr, error) {
	select {
	case <-ctx.Done():
		return netip.Addr{}, ctx.Err()
	case <-time.After(d.delay):
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.lookups++
	if d.address == "" {
		return netip.Addr{}, errors.New("lookup failed")
	}
	return netip.MustParseAddr(d.address), nil
}

func (d *watchDetector) set(address string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.address = address
}

func (d *watchDetector) lookupCount() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.lookups
}

func TestFailureStreak(t *testing.T) {
	const (
		unlocked    = probe.StateUnlocked
		restricted  = probe.StateRestricted
		blocked     = probe.StateBlocked
		banned      = probe.StateBanned
		timeout     = probe.StateTimeout
		rateLimited = probe.StateRateLimited
	)
	for _, tt := range []struct {
		name       string
		recheck    bool
		cycles     int
		states     []probe.State
		wantState  probe.State
		wantStreak int
		wantCalls  int
	}{
		{"unlocked clears the streak", false, 3, []probe.State{blocked, blocked, unlocked}, unlocked, 0, 3},
		{"inconclusive keeps zero", true, 1, []probe.State{timeout}, timeout, 0, 1},
		{"inconclusive keeps the streak", false, 2, []probe.State{blocked, timeout}, timeout, 1, 2},
		{"rate limiting is inconclusive", true, 1, []probe.State{rateLimited}, rateLimited, 0, 1},
		{"failures add up without rechecks", false, 3, []probe.State{restricted, blocked, banned}, banned, 3, 3},
		{"recheck unlocked", true, 1, []probe.State{blocked, unlocked}, unlocked, 0, 2},
		{"recheck failed", true, 1, []probe.State{blocked, restricted}, restricted, 2, 2},
		{"recheck inconclusive", true, 1, []probe.State{blocked, timeout}, blocked, 1, 2},
		{"failure after an inconclusive recheck", true, 2, []probe.State{blocked, timeout, banned}, banned, 2, 3},
		{"inconclusive is never rechecked", true, 2, []probe.State{blocked, timeout, timeout}, timeout, 1, 3},
		{"lasting failure is rechecked once", true, 4, []probe.State{blocked}, blocked, 5, 5},
		{"new failure after recovery is rechecked", true, 3, []probe.State{blocked, blocked, unlocked, blocked, blocked}, blocked, 2, 5},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := config.Default()
			cfg.RecheckFailures = tt.recheck
			s := newScript(0, map[string][]probe.State{"4": tt.states})
			r := New(cfg, []probe.Probe{s.probe("service")}, &watchDetector{families: "4"})
			var snapshot Snapshot
			for range tt.cycles {
				snapshot = r.RunOnce(context.Background())
			}
			got := snapshot.Results[0]
			if got.State != tt.wantState || got.FailureStreak != tt.wantStreak || len(s.callTimes()) != tt.wantCalls {
				t.Fatalf("state=%s streak=%d calls=%d, want %s/%d/%d",
					got.State, got.FailureStreak, len(s.callTimes()), tt.wantState, tt.wantStreak, tt.wantCalls)
			}
		})
	}
}

func TestFailureStreakPerIPFamily(t *testing.T) {
	cfg := config.Default()
	cfg.RecheckFailures = true
	s := newScript(0, map[string][]probe.State{"4": {probe.StateUnlocked}, "6": {probe.StateBlocked}})
	r := New(cfg, []probe.Probe{s.probe("service")}, &watchDetector{families: "46"})
	r.RunOnce(context.Background())
	results := r.RunOnce(context.Background()).Results
	if results[0].FailureStreak != 0 || results[1].FailureStreak != 3 {
		t.Fatalf("streaks: IPv4=%d IPv6=%d, want 0 and 3", results[0].FailureStreak, results[1].FailureStreak)
	}
	if len(s.calls["4"]) != 2 || len(s.calls["6"]) != 3 {
		t.Fatalf("calls: IPv4=%d IPv6=%d, want 2 and 3", len(s.calls["4"]), len(s.calls["6"]))
	}
}

func TestRechecksRunTogetherWithinConcurrencyLimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cfg := config.Default()
		cfg.RecheckFailures = true
		cfg.Concurrency = 2
		var running, peak atomic.Int32
		var catalog []probe.Probe
		calls := make([]atomic.Int32, 4)
		for index, id := range []string{"a", "b", "c", "d"} {
			catalog = append(catalog, probe.Probe{ID: id, Groups: []string{"global"}, IPv4: true,
				Check: func(context.Context, *probe.Client) probe.Outcome {
					calls[index].Add(1)
					now := running.Add(1)
					defer running.Add(-1)
					for old := peak.Load(); now > old && !peak.CompareAndSwap(old, now); old = peak.Load() {
					}
					time.Sleep(time.Second)
					return probe.Outcome{State: probe.StateBlocked}
				}})
		}
		snapshot := New(cfg, catalog, &watchDetector{families: "4"}).RunOnce(context.Background())
		for index := range calls {
			if got := calls[index].Load(); got != 2 {
				t.Errorf("service %d was probed %d times, want 2", index, got)
			}
		}
		if peak.Load() != 2 {
			t.Errorf("peak concurrency = %d, want 2", peak.Load())
		}
		if snapshot.Duration != 4*time.Second {
			t.Errorf("cycle took %s, want 4s", snapshot.Duration)
		}
	})
}

// startWatch runs the loop with both options on until the test ends.
func startWatch(t *testing.T, s *script, detector *watchDetector) *Runner {
	t.Helper()
	cfg := config.Default()
	cfg.RecheckFailures = true
	cfg.WatchPublicIP = true
	return start(t, cfg, s, detector)
}

func start(t *testing.T, cfg config.Config, s *script, detector *watchDetector) *Runner {
	t.Helper()
	r := New(cfg, []probe.Probe{s.probe("service")}, detector)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go r.Run(ctx)
	return r
}

// sleepUntil moves the fake clock to the given time after the start and lets
// everything due by then finish.
func sleepUntil(s *script, at time.Duration) {
	time.Sleep(at - time.Since(s.epoch))
	synctest.Wait()
}

func wantCalls(t *testing.T, s *script, want ...time.Duration) {
	t.Helper()
	if got := s.callTimes(); !reflect.DeepEqual(got, want) {
		t.Errorf("probed at %v, want %v", got, want)
	}
}

func wantPublicIP(t *testing.T, r *Runner, s *script, since time.Duration, changes int) {
	t.Helper()
	snapshot := r.Snapshot()
	if got := snapshot.PublicIPSince.Sub(s.epoch); got != since || snapshot.PublicIPChanges != changes {
		t.Errorf("public IP since %s with %d changes, want %s with %d", got, snapshot.PublicIPChanges, since, changes)
	}
}

func TestPublicIPChangeRestartsTheInterval(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newScript(0, map[string][]probe.State{"4": {probe.StateUnlocked}})
		detector := &watchDetector{families: "4", address: oldIP}
		r := startWatch(t, s, detector)

		sleepUntil(s, 19*time.Minute+30*time.Second)
		wantCalls(t, s, 0)
		wantPublicIP(t, r, s, 0, 0)
		detector.set(newIP)
		sleepUntil(s, 49*time.Minute)
		wantCalls(t, s, 0, 20*time.Minute)
		wantPublicIP(t, r, s, 20*time.Minute, 1)
		sleepUntil(s, 51*time.Minute)
		wantCalls(t, s, 0, 20*time.Minute, 50*time.Minute)
		wantPublicIP(t, r, s, 20*time.Minute, 1)
	})
}

func TestPublicIPChangeIsPublishedWithItsResults(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newScript(5*time.Second, map[string][]probe.State{
			"4": {probe.StateBlocked, probe.StateBlocked, probe.StateRestricted},
			"6": {probe.StateBlocked},
		})
		detector := &watchDetector{families: "46", address: oldIP}
		r := startWatch(t, s, detector)

		// The first cycle probes and rechecks: 0s to 10s.
		sleepUntil(s, 20*time.Second)
		before := r.Snapshot()
		detector.set(newIP)

		// The change is seen at 70s, and the new cycle ends at 80s.
		sleepUntil(s, 79*time.Second)
		if !r.Running() {
			t.Error("the change did not start a cycle")
		}
		if got := r.Snapshot(); !reflect.DeepEqual(got, before) {
			t.Errorf("snapshot changed before the cycle ended: %+v", got)
		}

		sleepUntil(s, 80*time.Second)
		wantPublicIP(t, r, s, 70*time.Second, 1)
		after := r.Snapshot()
		if got := after.CompletedAt.Sub(s.epoch); got != 80*time.Second {
			t.Errorf("cycle completed at %s, want 1m20s", got)
		}
		// IPv4 starts over and is rechecked; IPv6 keeps counting.
		if got := after.Results; got[0].FailureStreak != 2 || got[1].FailureStreak != 3 {
			t.Errorf("streaks: IPv4=%d IPv6=%d, want 2 and 3", got[0].FailureStreak, got[1].FailureStreak)
		}
		if got := after.Results[0]; got.State != probe.StateRestricted || got.Timestamp.Sub(s.epoch) < 75*time.Second {
			t.Errorf("IPv4 result is not from the new address: %+v", got)
		}
		wantCalls(t, s, 0, 5*time.Second, 70*time.Second, 75*time.Second)
	})
}

// A failure on the old address and its recheck on the new one must never be
// published as two failures in a row.
func TestPublicIPChangeDuringCycleDiscardsItsResults(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newScript(10*time.Second, map[string][]probe.State{
			"4": {probe.StateUnlocked, probe.StateBlocked, probe.StateBlocked, probe.StateUnlocked},
		})
		detector := &watchDetector{families: "4", address: oldIP}
		r := startWatch(t, s, detector)

		sleepUntil(s, time.Minute)
		before := r.Snapshot()
		if !before.Ready() {
			t.Fatal("the first cycle was not published")
		}

		// The second cycle probes at 30m10s and rechecks at 30m20s.
		sleepUntil(s, 30*time.Minute+15*time.Second)
		detector.set(newIP)
		sleepUntil(s, 30*time.Minute+39*time.Second)
		if got := r.Snapshot(); !reflect.DeepEqual(got, before) {
			t.Errorf("published results from two addresses: %+v", got)
		}

		sleepUntil(s, 30*time.Minute+40*time.Second)
		wantPublicIP(t, r, s, 30*time.Minute+30*time.Second, 1)
		if got := r.Snapshot().Results[0]; got.State != probe.StateUnlocked || got.FailureStreak != 0 {
			t.Errorf("state=%s streak=%d, want unlocked and 0", got.State, got.FailureStreak)
		}
		wantCalls(t, s, 0, 30*time.Minute+10*time.Second, 30*time.Minute+20*time.Second, 30*time.Minute+30*time.Second)
	})
}

// Shutting down while the address is looked up must neither probe nor publish.
func TestStopDuringPublicIPLookup(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cfg := config.Default()
		cfg.WatchPublicIP = true
		s := newScript(0, map[string][]probe.State{"4": {probe.StateUnlocked}})
		detector := &watchDetector{families: "4", address: oldIP, delay: 5 * time.Second}
		r := New(cfg, []probe.Probe{s.probe("service")}, detector)
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() { r.Run(ctx); close(done) }()

		// The first cycle waits for the lookup; the next is due 30 minutes later.
		sleepUntil(s, 30*time.Minute+4*time.Second)
		before := r.Snapshot()
		sleepUntil(s, 30*time.Minute+6*time.Second)
		cancel()
		<-done
		wantCalls(t, s, 5*time.Second)
		if got := r.Snapshot(); !reflect.DeepEqual(got, before) {
			t.Errorf("snapshot changed while stopping: %+v", got)
		}
	})
}

// A scheduled cycle that comes due together with an address change must not
// publish results from the new address under the old state.
func TestPublicIPChangeAtScheduledCycleRunsOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newScript(0, map[string][]probe.State{"4": {probe.StateBlocked}})
		detector := &watchDetector{families: "4", address: oldIP}
		r := startWatch(t, s, detector)

		sleepUntil(s, 29*time.Minute+30*time.Second)
		detector.set(newIP)
		sleepUntil(s, 59*time.Minute)
		wantCalls(t, s, 0, 0, 30*time.Minute, 30*time.Minute)
		wantPublicIP(t, r, s, 30*time.Minute, 1)
		if got := r.Snapshot().Results[0].FailureStreak; got != 2 {
			t.Errorf("streak = %d, want 2", got)
		}
	})
}

func TestPublicIPLookupFailureChangesNothing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newScript(0, map[string][]probe.State{"4": {probe.StateBlocked}})
		detector := &watchDetector{families: "4"}
		r := startWatch(t, s, detector)

		// Nothing is reported until the address has been seen once.
		sleepUntil(s, 10*time.Minute)
		if !r.Snapshot().PublicIPSince.IsZero() {
			t.Error("reported an address that was never seen")
		}
		detector.set(oldIP)
		sleepUntil(s, 40*time.Minute)
		wantPublicIP(t, r, s, 0, 0)

		detector.set("")
		sleepUntil(s, 50*time.Minute)
		detector.set(oldIP)
		sleepUntil(s, 61*time.Minute)
		wantCalls(t, s, 0, 0, 30*time.Minute, 60*time.Minute)
		wantPublicIP(t, r, s, 0, 0)
		if got := r.Snapshot().Results[0].FailureStreak; got != 4 {
			t.Errorf("streak = %d, want 4", got)
		}
	})
}

func TestOptionsOffKeepTheSchedule(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newScript(0, map[string][]probe.State{"4": {probe.StateBlocked}})
		detector := &watchDetector{families: "4", address: oldIP}
		r := start(t, config.Default(), s, detector)

		sleepUntil(s, 20*time.Minute)
		detector.set(newIP)
		sleepUntil(s, 61*time.Minute)
		wantCalls(t, s, 0, 30*time.Minute, 60*time.Minute)
		if got := detector.lookupCount(); got != 0 {
			t.Errorf("looked the public IP up %d times", got)
		}
		snapshot := r.Snapshot()
		if !snapshot.PublicIPSince.IsZero() || snapshot.PublicIPChanges != 0 || snapshot.Results[0].FailureStreak != 3 {
			t.Errorf("unexpected snapshot: %+v", snapshot)
		}
	})
}
