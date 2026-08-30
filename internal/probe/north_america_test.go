package probe

import "testing"

func TestParsePhilo(t *testing.T) {
	tests := []struct {
		name   string
		body   string
		state  State
		region string
	}{
		{name: "US allowed", body: "{\"status\":\"SUCCESS\",\"country\":\"US\"}", state: StateUnlocked, region: "us"},
		{name: "Canada blocked", body: "{\"status\":\"FAIL\",\"country\":\"CA\"}", state: StateBlocked, region: "ca"},
		{name: "missing country", body: "{\"status\":\"SUCCESS\"}", state: StateParseError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requireOutcome(t, parsePhilo([]byte(tt.body)), tt.state, tt.region)
		})
	}
}

func TestParseSlingTV(t *testing.T) {
	tests := []struct {
		name   string
		body   string
		state  State
		region string
	}{
		{name: "US allowed without legacy flags", body: "{\"country\":\"usa\",\"ip_restricted\":null}", state: StateUnlocked, region: "us"},
		{name: "Canada blocked", body: "{\"country\":\"can\"}", state: StateBlocked, region: "ca"},
		{name: "explicitly restricted", body: "{\"country\":\"usa\",\"ip_restricted\":true}", state: StateBlocked, region: "us"},
		{name: "explicit playback denial", body: "{\"country\":\"usa\",\"playback_allowed\":false}", state: StateBlocked, region: "us"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requireOutcome(t, parseSlingTV([]byte(tt.body)), tt.state, tt.region)
		})
	}
}

func TestParseCBCGem(t *testing.T) {
	tests := []struct {
		name   string
		body   string
		state  State
		region string
	}{
		{name: "Canada", body: "prefix CBC.APP.SC.LOCALGEO=JSON.parse('{\"geo\":{\"country\":\"CA\"}}'); suffix", state: StateUnlocked, region: "ca"},
		{name: "United States", body: "CBC.APP.SC.LOCALGEO=JSON.parse('{\"geo\":{\"country\":\"US\"}}');", state: StateBlocked, region: "us"},
		{name: "missing payload", body: "const country = 'CA';", state: StateParseError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requireOutcome(t, parseCBCGem([]byte(tt.body)), tt.state, tt.region)
		})
	}
}
