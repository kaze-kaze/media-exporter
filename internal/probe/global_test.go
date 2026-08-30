package probe

import "testing"

func TestDisneySupportedPattern(t *testing.T) {
	match := disneySupportedPattern.FindSubmatch([]byte(`{"inSupportedLocation": true}`))
	if len(match) != 2 || string(match[1]) != "true" {
		t.Fatalf("unexpected match: %q", match)
	}
}

func TestParseDAZN(t *testing.T) {
	tests := []struct {
		name   string
		body   string
		state  State
		region string
	}{
		{name: "allowed", body: "{\"Region\":{\"isAllowed\":true,\"GeolocatedCountry\":\"US\"}}", state: StateUnlocked, region: "us"},
		{name: "blocked", body: "{\"Region\":{\"isAllowed\":false,\"GeolocatedCountry\":\"CN\"}}", state: StateBlocked, region: "cn"},
		{name: "missing flag", body: "{\"Region\":{\"GeolocatedCountry\":\"US\"}}", state: StateParseError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requireOutcome(t, parseDAZN([]byte(tt.body)), tt.state, tt.region)
		})
	}
}

func TestParamountDestination(t *testing.T) {
	tests := []struct {
		name    string
		target  string
		region  string
		blocked bool
		wantErr bool
	}{
		{name: "US root", target: "https://www.paramountplus.com/", region: "us"},
		{name: "regional site", target: "https://www.paramountplus.com/gb/", region: "gb"},
		{name: "unsupported landing", target: "https://www.paramountplus.com/intl/", blocked: true},
		{name: "wrong host", target: "https://example.com/", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			region, blocked, err := paramountDestination(tt.target)
			if (err != nil) != tt.wantErr || region != tt.region || blocked != tt.blocked {
				t.Fatalf("paramountDestination() = (%q, %v, %v), want (%q, %v, error=%v)", region, blocked, err, tt.region, tt.blocked, tt.wantErr)
			}
		})
	}
}
