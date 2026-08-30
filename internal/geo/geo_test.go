package geo

import "testing"

func TestParseTraceCountry(t *testing.T) {
	if got := ParseTraceCountry("fl=1\nloc=US\n"); got != "US" {
		t.Fatalf("ParseTraceCountry() = %q, want US", got)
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
