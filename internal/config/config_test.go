package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestLoadNormalizesConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	data := []byte(`{
  "language": " ZH ",
  "listen": " :9111 ",
  "interval_minutes": 30,
  "selection": " North-America ",
  "detected_country": " us ",
  "allowlist": ["192.0.2.8"],
  "concurrency": 4,
  "request_timeout_seconds": 12
}`)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Language != "zh" || cfg.Listen != ":9111" || cfg.Selection != "north-america" || cfg.DetectedCountry != "US" {
		t.Fatalf("config was not normalized: %+v", cfg)
	}
	wantAllowlist := []string{"192.0.2.8/32", "127.0.0.1/32", "::1/128"}
	if !reflect.DeepEqual(cfg.Allowlist, wantAllowlist) {
		t.Fatalf("allowlist = %v, want %v", cfg.Allowlist, wantAllowlist)
	}
}

func TestLoadRejectsTrailingJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{} {}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("Load accepted trailing JSON")
	}
}

func TestValidateRejectsInvalidPort(t *testing.T) {
	cfg := Default()
	cfg.Listen = ":not-a-port"
	if err := cfg.Validate(); err == nil {
		t.Fatal("Validate accepted a non-numeric port")
	}
}

func TestParseAllowlistSupportsAddressesAndCIDR(t *testing.T) {
	prefixes, err := ParseAllowlist([]string{"198.51.100.7", "2001:db8::/48"})
	if err != nil {
		t.Fatal(err)
	}
	got := make([]string, 0, len(prefixes))
	for _, prefix := range prefixes {
		got = append(got, prefix.String())
	}
	want := []string{"198.51.100.7/32", "2001:db8::/48", "127.0.0.1/32", "::1/128"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("prefixes = %v, want %v", got, want)
	}
}

func TestParseAllowlistRejectsIPv6Zone(t *testing.T) {
	if _, err := ParseAllowlist([]string{"fe80::1%eth0"}); err == nil {
		t.Fatal("ParseAllowlist accepted an IPv6 zone")
	}
}

func TestValidateListenHost(t *testing.T) {
	for _, tt := range []struct {
		listen string
		valid  bool
	}{
		{listen: ":9111", valid: true},
		{listen: "0.0.0.0:9111", valid: true},
		{listen: "127.0.0.1:9111", valid: true},
		{listen: "192.0.2.10:9111", valid: true},
		{listen: "[::]:9111", valid: true},
		{listen: "[::1]:9111", valid: true},
		{listen: "localhost:9111", valid: true},
		{listen: "exporter.example.com:9111", valid: true},
		{listen: "127.0.0.1 :9111", valid: false},
	} {
		cfg := Default()
		cfg.Listen = tt.listen
		err := cfg.Validate()
		if tt.valid && err != nil {
			t.Errorf("Validate(%q) = %v, want nil", tt.listen, err)
		}
		if !tt.valid && err == nil {
			t.Errorf("Validate(%q) accepted an unusable bind address", tt.listen)
		}
	}
}

func TestRecheckAndWatchOptions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	cfg := Default()
	if err := Write(path, cfg, 0o600); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// Earlier releases reject unknown keys, so defaults must not write them.
	if strings.Contains(string(data), "recheck_failures") || strings.Contains(string(data), "watch_public_ip") ||
		strings.Contains(string(data), "retry_inconclusive") {
		t.Fatalf("disabled options were written: %s", data)
	}
	if cfg, err = Load(path); err != nil || cfg.RecheckFailures || cfg.WatchPublicIP || cfg.RetryInconclusive {
		t.Fatalf("config without the options: %+v, err=%v", cfg, err)
	}

	if err := os.WriteFile(path, []byte(`{"recheck_failures": true, "watch_public_ip": true, "retry_inconclusive": true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if cfg, err = Load(path); err != nil || !cfg.RecheckFailures || !cfg.WatchPublicIP || !cfg.RetryInconclusive {
		t.Fatalf("config with the options: %+v, err=%v", cfg, err)
	}
	if err := Write(path, cfg, 0o600); err != nil {
		t.Fatal(err)
	}
	if again, err := Load(path); err != nil || !reflect.DeepEqual(again, cfg) {
		t.Fatalf("round trip: %+v, err=%v, want %+v", again, err, cfg)
	}
}
