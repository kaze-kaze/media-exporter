package runner

import (
	"context"
	"errors"
	"net/netip"
	"reflect"
	"testing"

	"github.com/kaze-kaze/media-exporter/internal/config"
	"github.com/kaze-kaze/media-exporter/internal/geo"
	"github.com/kaze-kaze/media-exporter/internal/probe"
)

// noPublicIP completes the Detector interface for tests that do not watch it.
type noPublicIP struct{}

func (noPublicIP) PublicIPv4(context.Context) (netip.Addr, error) {
	return netip.Addr{}, errors.New("not watched")
}

type fakeDetector struct{ noPublicIP }

func (fakeDetector) Detect(_ context.Context, ipVersion string) (geo.Result, error) {
	if ipVersion == "4" {
		return geo.Result{Available: true, Country: "JP", Source: "test"}, nil
	}
	return geo.Result{}, errors.New("IPv6 unavailable")
}

func TestRunOnceSelectsDetectedRegion(t *testing.T) {
	cfg := config.Default()
	catalog := []probe.Probe{
		{ID: "global", Name: "Global", Groups: []string{"global"}, IPv4: true, Check: unlocked},
		{ID: "japan", Name: "Japan", Groups: []string{"japan"}, IPv4: true, Check: unlocked},
		{ID: "europe", Name: "Europe", Groups: []string{"europe"}, IPv4: true, Check: unlocked},
	}
	r := New(cfg, catalog, fakeDetector{})
	snapshot := r.RunOnce(context.Background())

	got := make([]string, 0, len(snapshot.Results))
	for _, result := range snapshot.Results {
		got = append(got, result.Service)
	}
	if want := []string{"global", "japan"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("services = %v, want %v", got, want)
	}
	if !snapshot.Ready() || snapshot.Geo[0].Country != "JP" || snapshot.Geo[0].Group != "japan" {
		t.Fatalf("unexpected snapshot: %+v", snapshot)
	}
}

func TestSnapshotReturnsCopy(t *testing.T) {
	cfg := config.Default()
	catalog := []probe.Probe{{ID: "global", Name: "Global", Groups: []string{"global"}, IPv4: true, Check: unlocked}}
	r := New(cfg, catalog, fakeDetector{})
	r.RunOnce(context.Background())

	first := r.Snapshot()
	first.Results[0].Service = "changed"
	if got := r.Snapshot().Results[0].Service; got != "global" {
		t.Fatalf("stored snapshot was mutated: %q", got)
	}
}

func TestCanceledResultPreservesProbeGroup(t *testing.T) {
	result := canceledResult(probe.Probe{ID: "test", Name: "Test", Groups: []string{"europe"}}, "4", context.Canceled)
	if result.ProbeGroup != "europe" {
		t.Fatalf("probe group = %q, want europe", result.ProbeGroup)
	}
}

type unknownCountryDetector struct{ noPublicIP }

func (unknownCountryDetector) Detect(context.Context, string) (geo.Result, error) {
	return geo.Result{Available: true}, errors.New("country is missing")
}

func TestUnknownCountryStillProbesBothFamilies(t *testing.T) {
	cfg := config.Default()
	cfg.DetectedCountry = "JP"
	catalog := []probe.Probe{
		{ID: "global", Groups: []string{"global"}, IPv4: true, IPv6: true, Check: unlocked},
		{ID: "japan", Groups: []string{"japan"}, IPv4: true, IPv6: true, Check: unlocked},
	}
	snapshot := New(cfg, catalog, unknownCountryDetector{}).RunOnce(context.Background())
	var got []string
	for _, result := range snapshot.Results {
		got = append(got, result.Service+"/"+result.IPVersion)
	}
	if want := []string{"global/4", "global/6", "japan/4", "japan/6"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("probes=%v, want %v", got, want)
	}
	for _, status := range snapshot.Geo {
		if !status.Available || status.Country != "" || status.Error == "" {
			t.Fatalf("unexpected geo status: %+v", status)
		}
	}
}

func unlocked(context.Context, *probe.Client) probe.Outcome {
	return probe.Outcome{State: probe.StateUnlocked}
}
