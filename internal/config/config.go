package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultListen          = ":9111"
	DefaultIntervalMinutes = 30
	DefaultConcurrency     = 4
	DefaultRequestTimeout  = 12
)

var SupportedSelections = []string{
	"auto",
	"global",
	"north-america",
	"europe",
	"japan",
	"korea",
	"hong-kong",
	"taiwan",
	"southeast-asia",
	"oceania",
	"ai",
	"all",
}

type Config struct {
	Language              string   `json:"language"`
	Listen                string   `json:"listen"`
	IntervalMinutes       int      `json:"interval_minutes"`
	Selection             string   `json:"selection"`
	DetectedCountry       string   `json:"detected_country,omitempty"`
	Allowlist             []string `json:"allowlist"`
	Concurrency           int      `json:"concurrency"`
	RequestTimeoutSeconds int      `json:"request_timeout_seconds"`
	RecheckFailures       bool     `json:"recheck_failures,omitempty"`
	WatchPublicIP         bool     `json:"watch_public_ip,omitempty"`
	RetryInconclusive     bool     `json:"retry_inconclusive,omitempty"`
}

func Default() Config {
	return Config{
		Language:              "en",
		Listen:                DefaultListen,
		IntervalMinutes:       DefaultIntervalMinutes,
		Selection:             "auto",
		Allowlist:             []string{"127.0.0.1/32", "::1/128"},
		Concurrency:           DefaultConcurrency,
		RequestTimeoutSeconds: DefaultRequestTimeout,
	}
}

func Load(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read config: %w", err)
	}

	cfg := Default()
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&cfg); err != nil {
		return Config{}, fmt.Errorf("decode config: %w", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		if err == nil {
			return Config{}, errors.New("decode config: trailing data")
		}
		return Config{}, fmt.Errorf("decode config: trailing data: %w", err)
	}
	cfg = cfg.Normalize()
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func Write(path string, cfg Config, mode os.FileMode) error {
	cfg = cfg.Normalize()
	if err := cfg.Validate(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("encode config: %w", err)
	}
	data = append(data, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return fmt.Errorf("create config directory: %w", err)
	}
	if err := os.WriteFile(path, data, mode); err != nil {
		return fmt.Errorf("write config: %w", err)
	}
	return nil
}

func (c Config) Validate() error {
	c = c.Normalize()
	if c.Language != "en" && c.Language != "zh" {
		return errors.New("language must be en or zh")
	}

	host, port, err := net.SplitHostPort(c.Listen)
	if err != nil || port == "" {
		return fmt.Errorf("invalid listen address %q", c.Listen)
	}
	if strings.ContainsAny(host, " \t\r\n") {
		return fmt.Errorf("invalid listen host %q", host)
	}
	portNumber, err := strconv.Atoi(port)
	if err != nil || portNumber < 1 || portNumber > 65535 {
		return fmt.Errorf("invalid listen port %q", port)
	}
	if c.IntervalMinutes < 1 {
		return errors.New("interval_minutes must be at least 1")
	}
	if c.Concurrency < 1 || c.Concurrency > 32 {
		return errors.New("concurrency must be between 1 and 32")
	}
	if c.RequestTimeoutSeconds < 3 || c.RequestTimeoutSeconds > 60 {
		return errors.New("request_timeout_seconds must be between 3 and 60")
	}
	if !slices.Contains(SupportedSelections, c.Selection) {
		return fmt.Errorf("unsupported selection %q", c.Selection)
	}
	if len(c.Allowlist) == 0 {
		return errors.New("allowlist must not be empty")
	}
	if _, err := ParseAllowlist(c.Allowlist); err != nil {
		return err
	}
	if country := strings.TrimSpace(c.DetectedCountry); country != "" && !validCountryCode(country) {
		return fmt.Errorf("invalid detected_country %q", c.DetectedCountry)
	}
	return nil
}

func (c Config) Normalize() Config {
	c.Language = strings.ToLower(strings.TrimSpace(c.Language))
	c.Listen = strings.TrimSpace(c.Listen)
	c.Selection = strings.ToLower(strings.TrimSpace(c.Selection))
	c.DetectedCountry = strings.ToUpper(strings.TrimSpace(c.DetectedCountry))

	prefixes, err := ParseAllowlist(c.Allowlist)
	if err == nil {
		c.Allowlist = make([]string, 0, len(prefixes))
		for _, prefix := range prefixes {
			c.Allowlist = append(c.Allowlist, prefix.String())
		}
	}
	return c
}

func (c Config) Interval() time.Duration {
	return time.Duration(c.IntervalMinutes) * time.Minute
}

func (c Config) RequestTimeout() time.Duration {
	return time.Duration(c.RequestTimeoutSeconds) * time.Second
}

func ParseAllowlist(values []string) ([]netip.Prefix, error) {
	prefixes := make([]netip.Prefix, 0, len(values)+2)
	seen := make(map[netip.Prefix]struct{})
	for _, raw := range values {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		prefix, err := parsePrefix(raw)
		if err != nil {
			return nil, fmt.Errorf("invalid allowlist entry %q: %w", raw, err)
		}
		prefix = prefix.Masked()
		if _, ok := seen[prefix]; !ok {
			seen[prefix] = struct{}{}
			prefixes = append(prefixes, prefix)
		}
	}

	for _, loopback := range []string{"127.0.0.1/32", "::1/128"} {
		prefix := netip.MustParsePrefix(loopback)
		if _, ok := seen[prefix]; !ok {
			prefixes = append(prefixes, prefix)
		}
	}
	return prefixes, nil
}

func parsePrefix(value string) (netip.Prefix, error) {
	if prefix, err := netip.ParsePrefix(value); err == nil {
		return prefix, nil
	}
	addr, err := netip.ParseAddr(value)
	if err != nil {
		return netip.Prefix{}, errors.New("expected an IPv4/IPv6 address or CIDR")
	}
	if addr.Zone() != "" {
		return netip.Prefix{}, errors.New("IPv6 zones are not supported")
	}
	return netip.PrefixFrom(addr, addr.BitLen()), nil
}

func validCountryCode(value string) bool {
	value = strings.TrimSpace(value)
	if len(value) != 2 {
		return false
	}
	for _, r := range value {
		if (r < 'A' || r > 'Z') && (r < 'a' || r > 'z') {
			return false
		}
	}
	return true
}
