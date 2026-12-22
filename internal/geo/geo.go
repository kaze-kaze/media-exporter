package geo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/kaze-kaze/media-exporter/internal/netutil"
)

const cloudflareTraceURL = "https://www.cloudflare.com/cdn-cgi/trace"

type Result struct {
	Available bool
	Country   string
	Source    string
}

type Detector struct {
	timeout time.Duration
}

func NewDetector(timeout time.Duration) *Detector {
	if timeout <= 0 || timeout > 8*time.Second {
		timeout = 6 * time.Second
	}
	return &Detector{timeout: timeout}
}

func (d *Detector) Detect(ctx context.Context, ipVersion string) (Result, error) {
	client := netutil.NewHTTPClient(ipVersion, d.timeout)
	defer client.CloseIdleConnections()
	return d.detect(ctx, client)
}

// PublicIPv4 returns the address that direct outbound IPv4 connections come from.
func (d *Detector) PublicIPv4(ctx context.Context) (netip.Addr, error) {
	client := netutil.NewHTTPClient("4", d.timeout)
	defer client.CloseIdleConnections()
	return publicIPv4(ctx, client)
}

func publicIPv4(ctx context.Context, client *http.Client) (netip.Addr, error) {
	body, _, err := get(ctx, client, cloudflareTraceURL)
	if err != nil {
		return netip.Addr{}, fmt.Errorf("cloudflare: %w", err)
	}
	addr := ParseTraceIP(string(body))
	if !addr.Is4() {
		return netip.Addr{}, errors.New("cloudflare: IPv4 address is missing")
	}
	return addr, nil
}

func (d *Detector) detect(ctx context.Context, client *http.Client) (Result, error) {
	checks := []func(context.Context, *http.Client) (Result, error){
		detectCloudflare,
		detectIPSB,
		detectIPInfo,
	}
	var errs []error
	var partial Result
	for _, check := range checks {
		if err := ctx.Err(); err != nil {
			return partial, err
		}
		detectCtx, cancel := context.WithTimeout(ctx, d.timeout)
		result, err := check(detectCtx, client)
		cancel()
		partial.Available = partial.Available || result.Available
		if err == nil && result.Country != "" {
			return result, nil
		}
		if err != nil {
			errs = append(errs, err)
		}
	}
	if len(errs) == 0 {
		errs = append(errs, errors.New("country could not be detected"))
	}
	return partial, errors.Join(errs...)
}

func detectCloudflare(ctx context.Context, client *http.Client) (Result, error) {
	body, status, err := get(ctx, client, cloudflareTraceURL)
	if err != nil {
		return Result{Available: status != 0}, fmt.Errorf("cloudflare: %w", err)
	}
	country := ParseTraceCountry(string(body))
	if country == "" {
		return Result{Available: true}, errors.New("cloudflare: country is missing")
	}
	return Result{Available: true, Country: country, Source: "cloudflare"}, nil
}

func detectIPSB(ctx context.Context, client *http.Client) (Result, error) {
	body, status, err := get(ctx, client, "https://api.ip.sb/geoip")
	if err != nil {
		return Result{Available: status != 0}, fmt.Errorf("ip.sb: %w", err)
	}
	var response struct {
		CountryCode string `json:"country_code"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return Result{Available: true}, fmt.Errorf("ip.sb response: %w", err)
	}
	country := NormalizeCountry(response.CountryCode)
	if country == "" {
		return Result{Available: true}, errors.New("ip.sb: country is missing")
	}
	return Result{Available: true, Country: country, Source: "ip.sb"}, nil
}

func detectIPInfo(ctx context.Context, client *http.Client) (Result, error) {
	body, status, err := get(ctx, client, "https://ipinfo.io/country")
	if err != nil {
		return Result{Available: status != 0}, fmt.Errorf("ipinfo: %w", err)
	}
	country := NormalizeCountry(string(body))
	if country == "" {
		return Result{Available: true}, errors.New("ipinfo: country is missing")
	}
	return Result{Available: true, Country: country, Source: "ipinfo"}, nil
}

func get(ctx context.Context, client *http.Client, url string) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("User-Agent", netutil.BrowserUserAgent)
	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	body, err := netutil.ReadBody(resp)
	if err != nil {
		return nil, resp.StatusCode, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, resp.StatusCode, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return body, resp.StatusCode, nil
}

func ParseTraceCountry(body string) string {
	for _, line := range strings.Split(body, "\n") {
		if value, ok := strings.CutPrefix(strings.TrimSpace(line), "loc="); ok {
			return NormalizeCountry(value)
		}
	}
	return ""
}

// ParseTraceIP returns the zero Addr when the trace has no valid address.
func ParseTraceIP(body string) netip.Addr {
	for _, line := range strings.Split(body, "\n") {
		if value, ok := strings.CutPrefix(strings.TrimSpace(line), "ip="); ok {
			addr, _ := netip.ParseAddr(value)
			return addr
		}
	}
	return netip.Addr{}
}

func NormalizeCountry(value string) string {
	value = strings.ToUpper(strings.TrimSpace(value))
	if len(value) != 2 {
		return ""
	}
	for _, char := range value {
		if char < 'A' || char > 'Z' {
			return ""
		}
	}
	return value
}

func GroupForCountry(country string) string {
	country = NormalizeCountry(country)
	switch country {
	case "US", "CA", "MX":
		return "north-america"
	case "JP":
		return "japan"
	case "KR":
		return "korea"
	case "HK", "MO":
		return "hong-kong"
	case "TW":
		return "taiwan"
	case "SG", "MY", "TH", "ID", "VN", "PH", "IN", "BN", "KH", "LA", "MM":
		return "southeast-asia"
	case "AU", "NZ":
		return "oceania"
	case "GB", "IE", "FR", "DE", "NL", "BE", "LU", "CH", "AT", "ES", "PT", "IT", "DK", "NO", "SE", "FI", "IS", "PL", "CZ", "SK", "HU", "RO", "BG", "GR", "HR", "SI", "EE", "LV", "LT":
		return "europe"
	default:
		return "global"
	}
}
