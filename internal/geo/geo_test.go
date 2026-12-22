package geo

import (
	"net/netip"
	"testing"
)

func TestParseTraceCountry(t *testing.T) {
	if got := ParseTraceCountry("fl=1\nloc=US\n"); got != "US" {
		t.Fatalf("ParseTraceCountry() = %q, want US", got)
	}
}

func TestParseTraceIP(t *testing.T) {
	for body, want := range map[string]netip.Addr{
		"fl=1\nip=192.0.2.1\nloc=US\n": netip.MustParseAddr("192.0.2.1"),
		"ip=2001:db8::1\n":             netip.MustParseAddr("2001:db8::1"),
		"ip=unknown\n":                 {},
		"ip=\n":                        {},
		"loc=US\n":                     {},
	} {
		if got := ParseTraceIP(body); got != want {
			t.Errorf("ParseTraceIP(%q) = %v, want %v", body, got, want)
		}
	}
}

func TestGroupForCountry(t *testing.T) {
	tests := map[string]string{
		"US": "north-america",
		"GB": "europe",
		"JP": "japan",
		"SG": "southeast-asia",
		"BR": "global",
	}
	for country, want := range tests {
		if got := GroupForCountry(country); got != want {
			t.Fatalf("GroupForCountry(%q) = %q, want %q", country, got, want)
		}
	}
}
