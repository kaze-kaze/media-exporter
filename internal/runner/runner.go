package runner

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/kaze-kaze/media-exporter/internal/config"
	"github.com/kaze-kaze/media-exporter/internal/geo"
	"github.com/kaze-kaze/media-exporter/internal/probe"
)

type Detector interface {
	Detect(context.Context, string) (geo.Result, error)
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
}

func (s Snapshot) Ready() bool {
	return !s.CompletedAt.IsZero()
}

type Runner struct {
	cfg      config.Config
	catalog  []probe.Probe
	detector Detector

	runMu   sync.Mutex
	running atomic.Bool
	mu      sync.RWMutex
	last    Snapshot
}

func New(cfg config.Config, catalog []probe.Probe, detector Detector) *Runner {
	if catalog == nil {
		catalog = probe.Catalog()
	}
	if detector == nil {
		detector = geo.NewDetector(minDuration(cfg.RequestTimeout(), 6*time.Second))
	}
	return &Runner{cfg: cfg, catalog: append([]probe.Probe(nil), catalog...), detector: detector}
}

func (r *Runner) Run(ctx context.Context) {
	for {
		if ctx.Err() != nil {
			return
		}
		r.runAndStore(ctx)
		timer := time.NewTimer(r.cfg.Interval())
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func (r *Runner) RunOnce(ctx context.Context) Snapshot {
	return r.runAndStore(ctx)
}

func (r *Runner) Snapshot() Snapshot {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return cloneSnapshot(r.last)
}

func (r *Runner) Running() bool {
	return r.running.Load()
}

func (r *Runner) runAndStore(ctx context.Context) Snapshot {
	r.runMu.Lock()
	defer r.runMu.Unlock()
	r.running.Store(true)
	defer r.running.Store(false)

	snapshot := r.collect(ctx)
	r.mu.Lock()
	r.last = cloneSnapshot(snapshot)
	r.mu.Unlock()
	return snapshot
}

func (r *Runner) collect(ctx context.Context) Snapshot {
	started := time.Now()
	geoStatuses := r.detectGeo(ctx)
	families := availableFamilies(geoStatuses)

	type task struct {
		item      probe.Probe
		ipVersion string
	}
	tasks := make([]task, 0, len(r.catalog)*len(families))
	for _, ipVersion := range families {
		detectedGroup := r.groupForFamily(geoStatuses, ipVersion)
		for _, item := range probe.Select(r.catalog, r.cfg.Selection, detectedGroup) {
			tasks = append(tasks, task{item: item, ipVersion: ipVersion})
		}
	}

	results := make(chan probe.Result, len(tasks))
	semaphore := make(chan struct{}, r.cfg.Concurrency)
	var wg sync.WaitGroup
	for _, current := range tasks {
		current := current
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case semaphore <- struct{}{}:
				defer func() { <-semaphore }()
			case <-ctx.Done():
				results <- canceledResult(current.item, current.ipVersion, ctx.Err())
				return
			}
			results <- probe.Execute(ctx, current.item, current.ipVersion, r.cfg.RequestTimeout())
		}()
	}
	wg.Wait()
	close(results)

	collected := make([]probe.Result, 0, len(tasks))
	for result := range results {
		collected = append(collected, result)
	}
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
