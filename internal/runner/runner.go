package runner

import (
	"context"
	"fmt"
	"io"
	"log"
	"net/netip"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/kaze-kaze/media-exporter/internal/config"
	"github.com/kaze-kaze/media-exporter/internal/geo"
	"github.com/kaze-kaze/media-exporter/internal/probe"
)

const (
	publicIPCheckInterval = time.Minute

	// retryLimit bounds everything retries add to one cycle.
	retryLimit = time.Minute
	// lastingCycles is after how many inconclusive cycles in a row a service is
	// no longer retried.
	lastingCycles = 3
)

// retryPauses come before the first and the second retry. They grow because
// lost DNS queries and network trouble tend to come in bursts.
var retryPauses = []time.Duration{5 * time.Second, 15 * time.Second}

type Detector interface {
	Detect(context.Context, string) (geo.Result, error)
	PublicIPv4(context.Context) (netip.Addr, error)
}

type GeoStatus struct {
	IPVersion string
	Available bool
	Country   string
	Group     string
	Source    string
	Error     string
}

type Snapshot struct {
	StartedAt   time.Time
	CompletedAt time.Time
	Duration    time.Duration
	Results     []probe.Result
	Geo         []GeoStatus

	// PublicIPSince is zero when the public IPv4 address is not watched or has
	// not been seen yet.
	PublicIPSince   time.Time
	PublicIPChanges int
}

func (s Snapshot) Ready() bool {
	return !s.CompletedAt.IsZero()
}

type Runner struct {
	cfg       config.Config
	catalog   []probe.Probe
	detector  Detector
	startedAt time.Time
	logger    *log.Logger

	// runMu also guards the state carried from one cycle to the next.
	runMu           sync.Mutex
	streaks         map[streakKey]int
	inconclusive    map[streakKey]int // published cycles in a row
	publicIP        netip.Addr
	publicIPSince   time.Time
	publicIPChanges int

	running atomic.Bool
	mu      sync.RWMutex
	last    Snapshot
}

type streakKey struct {
	service   string
	ipVersion string
}

type task struct {
	item      probe.Probe
	ipVersion string
}

func New(cfg config.Config, catalog []probe.Probe, detector Detector) *Runner {
	if catalog == nil {
		catalog = probe.Catalog()
	}
	if detector == nil {
		detector = geo.NewDetector(minDuration(cfg.RequestTimeout(), 6*time.Second))
	}
	return &Runner{
		cfg:          cfg,
		catalog:      append([]probe.Probe(nil), catalog...),
		detector:     detector,
		startedAt:    time.Now(),
		logger:       log.New(io.Discard, "", 0),
		streaks:      make(map[streakKey]int),
		inconclusive: make(map[streakKey]int),
	}
}

// LogTo sends notes about retried probes to logger. Call it before Run.
func (r *Runner) LogTo(logger *log.Logger) {
	r.logger = logger
}

func (r *Runner) Run(ctx context.Context) {
	due := true
	var finished *Snapshot
	cycle := time.NewTimer(r.cfg.Interval())
	defer cycle.Stop()
	for {
		if r.publicIPChanged(ctx) {
			due = true
			finished = nil // its results may mix both addresses
		}
		if ctx.Err() != nil {
			return
		}
		if finished != nil {
			r.publish(*finished)
			finished = nil
		}
		if due {
			snapshot := r.runCycle(ctx)
			finished, due = &snapshot, false
			cycle.Reset(r.cfg.Interval())
			continue
		}
		var ipCheck <-chan time.Time
		if r.cfg.WatchPublicIP {
			ipCheck = time.After(publicIPCheckInterval)
		}
		select {
		case <-ctx.Done():
		case <-cycle.C:
			due = true
		case <-ipCheck:
		}
	}
}

// publicIPChanged looks the public IPv4 address up and reports whether it
// differs from the last one seen. The new state only becomes visible in the
// snapshot of the next cycle, together with results measured on that address.
func (r *Runner) publicIPChanged(ctx context.Context) bool {
	if !r.cfg.WatchPublicIP {
		return false
	}
	addr, err := r.detector.PublicIPv4(ctx)
	if err != nil || addr == r.publicIP {
		return false
	}

	r.runMu.Lock()
	defer r.runMu.Unlock()
	first := !r.publicIP.IsValid()
	r.publicIP = addr
	if first {
		r.publicIPSince = r.startedAt
		return false
	}
	r.publicIPSince = time.Now()
	r.publicIPChanges++
	for key := range r.streaks {
		if key.ipVersion == "4" {
			delete(r.streaks, key)
		}
	}
	return true
}

func (r *Runner) RunOnce(ctx context.Context) Snapshot {
	return r.publish(r.runCycle(ctx))
}

func (r *Runner) Snapshot() Snapshot {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return cloneSnapshot(r.last)
}

func (r *Runner) Running() bool {
	return r.running.Load()
}

func (r *Runner) runCycle(ctx context.Context) Snapshot {
	r.runMu.Lock()
	defer r.runMu.Unlock()
	r.running.Store(true)
	defer r.running.Store(false)
	return r.collect(ctx)
}

// publish makes the results of a finished cycle visible, together with the
// public IP state they were measured under.
func (r *Runner) publish(snapshot Snapshot) Snapshot {
	r.runMu.Lock()
	snapshot.PublicIPSince = r.publicIPSince
	snapshot.PublicIPChanges = r.publicIPChanges
	r.countInconclusive(snapshot.Results)
	r.runMu.Unlock()

	r.mu.Lock()
	defer r.mu.Unlock()
	r.last = cloneSnapshot(snapshot)
	return snapshot
}

func (r *Runner) collect(ctx context.Context) Snapshot {
	started := time.Now()
	geoStatuses := r.detectGeo(ctx)
	families := availableFamilies(geoStatuses)

	tasks := make([]task, 0, len(r.catalog)*len(families))
	for _, ipVersion := range families {
		detectedGroup := r.groupForFamily(geoStatuses, ipVersion)
		for _, item := range probe.Select(r.catalog, r.cfg.Selection, detectedGroup) {
			tasks = append(tasks, task{item: item, ipVersion: ipVersion})
		}
	}

	collected := r.execute(ctx, tasks)
	if r.cfg.RetryInconclusive {
		r.retryInconclusive(ctx, tasks, collected)
	}
	r.countFailures(ctx, tasks, collected)
	order := make(map[string]int, len(r.catalog))
	for index, item := range r.catalog {
		order[item.ID] = index
	}
	sort.SliceStable(collected, func(i, j int) bool {
		if order[collected[i].Service] != order[collected[j].Service] {
			return order[collected[i].Service] < order[collected[j].Service]
		}
		return collected[i].IPVersion < collected[j].IPVersion
	})

	completed := time.Now()
	return Snapshot{
		StartedAt:   started,
		CompletedAt: completed,
		Duration:    completed.Sub(started),
		Results:     collected,
		Geo:         geoStatuses,
	}
}

// execute runs the tasks under the concurrency limit and returns their results
// in the same order.
func (r *Runner) execute(ctx context.Context, tasks []task) []probe.Result {
	results := make([]probe.Result, len(tasks))
	semaphore := make(chan struct{}, r.cfg.Concurrency)
	var wg sync.WaitGroup
	for index, current := range tasks {
		index, current := index, current
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case semaphore <- struct{}{}:
				defer func() { <-semaphore }()
			case <-ctx.Done():
				results[index] = canceledResult(current.item, current.ipVersion, ctx.Err())
				return
			}
			results[index] = probe.Execute(ctx, current.item, current.ipVersion, r.cfg.RequestTimeout())
		}()
	}
	wg.Wait()
	return results
}

// retryInconclusive probes services without a clear answer again, up to twice.
// The first conclusive result replaces the original one; without any, the
// original stays. It runs before countFailures, so a failure found by a retry
// counts once and is rechecked like any other.
func (r *Runner) retryInconclusive(ctx context.Context, tasks []task, results []probe.Result) {
	var pending []int
	for index, result := range results {
		if result.Inconclusive() && r.inconclusive[keyOf(result)] < lastingCycles {
			pending = append(pending, index)
		}
	}
	retried := make(map[int]probe.Result, len(pending))
	for _, index := range pending {
		retried[index] = results[index]
	}

	retryCtx, cancel := context.WithTimeout(ctx, retryLimit)
	defer cancel()
	for _, pause := range retryPauses {
		if len(pending) == 0 {
			break
		}
		select {
		case <-retryCtx.Done():
		case <-time.After(pause):
		}
		if retryCtx.Err() != nil {
			break
		}
		repeated := make([]task, 0, len(pending))
		for _, index := range pending {
			repeated = append(repeated, tasks[index])
		}
		var left []int
		for position, result := range r.execute(retryCtx, repeated) {
			if result.Inconclusive() {
				left = append(left, pending[position])
			} else {
				results[pending[position]] = result
			}
		}
		pending = left
	}
	if ctx.Err() != nil {
		return // stopping: the cycle is not published
	}
	for index, result := range results {
		if first, ok := retried[index]; ok {
			r.logger.Printf("%s IPv%s: %s (%s%s), retried: %s",
				first.Service, first.IPVersion, first.State, first.Error, first.Info, result.State)
		}
	}
}

// countInconclusive notes for how many published cycles in a row each service
// has been inconclusive. A public IP change does not clear this: a lasting case
// would otherwise delay the first results on every new address.
func (r *Runner) countInconclusive(results []probe.Result) {
	for _, result := range results {
		if result.Inconclusive() {
			r.inconclusive[keyOf(result)]++
		} else {
			delete(r.inconclusive, keyOf(result))
		}
	}
}

// countFailures updates the failure streaks from the results of one cycle.
// With recheck_failures, a service that starts failing is probed once more, and
// the second result replaces the first unless it is inconclusive.
func (r *Runner) countFailures(ctx context.Context, tasks []task, results []probe.Result) {
	var rechecks []int
	for index, result := range results {
		if r.countResult(result) == 1 && result.Failed() && r.cfg.RecheckFailures {
			rechecks = append(rechecks, index)
		}
	}

	repeated := make([]task, 0, len(rechecks))
	for _, index := range rechecks {
		repeated = append(repeated, tasks[index])
	}
	for position, result := range r.execute(ctx, repeated) {
		r.countResult(result)
		if result.Failed() || result.State == probe.StateUnlocked {
			results[rechecks[position]] = result
		}
	}

	for index := range results {
		results[index].FailureStreak = r.streaks[keyOf(results[index])]
	}
}

// countResult applies one result to its streak and returns the new length.
// Inconclusive results leave the streak alone.
func (r *Runner) countResult(result probe.Result) int {
	key := keyOf(result)
	switch {
	case result.State == probe.StateUnlocked:
		delete(r.streaks, key)
	case result.Failed():
		r.streaks[key]++
	}
	return r.streaks[key]
}

func keyOf(result probe.Result) streakKey {
	return streakKey{service: result.Service, ipVersion: result.IPVersion}
}

func (r *Runner) detectGeo(ctx context.Context) []GeoStatus {
	statuses := make([]GeoStatus, 2)
	var wg sync.WaitGroup
	for index, ipVersion := range []string{"4", "6"} {
		index, ipVersion := index, ipVersion
		wg.Add(1)
		go func() {
			defer wg.Done()
			result, err := r.detector.Detect(ctx, ipVersion)
			status := GeoStatus{
				IPVersion: ipVersion,
				Available: result.Available,
				Country:   geo.NormalizeCountry(result.Country),
				Source:    result.Source,
			}
			status.Group = geo.GroupForCountry(status.Country)
			if err != nil {
				status.Error = err.Error()
			}
			statuses[index] = status
		}()
	}
	wg.Wait()
	return statuses
}

func (r *Runner) groupForFamily(statuses []GeoStatus, ipVersion string) string {
	for _, status := range statuses {
		if status.IPVersion == ipVersion && status.Country != "" {
			return status.Group
		}
	}
	return geo.GroupForCountry(r.cfg.DetectedCountry)
}

func availableFamilies(statuses []GeoStatus) []string {
	families := make([]string, 0, 2)
	for _, status := range statuses {
		if status.Available {
			families = append(families, status.IPVersion)
		}
	}
	if len(families) == 0 {
		return []string{"4"}
	}
	return families
}

func canceledResult(item probe.Probe, ipVersion string, err error) probe.Result {
	return probe.Result{
		Service:    item.ID,
		Name:       item.Name,
		ProbeGroup: item.Group(),
		IPVersion:  ipVersion,
		State:      probe.StateNetworkError,
		ErrorKind:  probe.ErrorNetwork,
		Error:      fmt.Sprint(err),
		Timestamp:  time.Now(),
	}
}

func cloneSnapshot(source Snapshot) Snapshot {
	source.Results = append([]probe.Result(nil), source.Results...)
	source.Geo = append([]GeoStatus(nil), source.Geo...)
	return source
}

func minDuration(a, b time.Duration) time.Duration {
	if a < b {
		return a
	}
	return b
}
