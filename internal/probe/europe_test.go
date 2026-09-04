package probe

import (
	"net/http"
	"testing"
)

func TestChannel4Outcome(t *testing.T) {
	requireOutcome(t, channel4Outcome(http.StatusOK, nil), StateUnexpected, "")
	requireOutcome(t, channel4Outcome(http.StatusForbidden, nil), StateBlocked, "gb")
	requireOutcome(t, channel4Outcome(http.StatusBadGateway, nil), StateUnexpected, "")
}

func TestParseFranceTV(t *testing.T) {
	tests := []struct {
		name   string
		body   string
		state  State
		region string
	}{
		{name: "France", body: "{\"reponse\":{\"geo_info\":{\"country_code\":\"FR\"}}}", state: StateUnlocked, region: "fr"},
		{name: "United States", body: "{\"reponse\":{\"geo_info\":{\"country_code\":\"US\"}}}", state: StateBlocked, region: "us"},
		{name: "missing country", body: "{\"reponse\":{\"geo_info\":{}}}", state: StateParseError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requireOutcome(t, parseFranceTV([]byte(tt.body)), tt.state, tt.region)
		})
	}
}

func TestCanalPlusOutcome(t *testing.T) {
	tests := []struct {
		name   string
		status int
		url    string
		state  State
	}{
		{name: "allowed", status: http.StatusOK, url: "https://www.canalplus.com/", state: StateUnlocked},
		{name: "blocked redirect", status: http.StatusNotFound, url: "https://www.canalplus.com/othercountry/", state: StateBlocked},
		{name: "WAF", status: http.StatusForbidden, url: "https://www.canalplus.com/", state: StateBanned},
		{name: "wrong host", status: http.StatusOK, url: "https://example.com/", state: StateParseError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			region := ""
			if tt.state == StateUnlocked || tt.state == StateBlocked {
				region = "fr"
			}
			requireOutcome(t, canalPlusOutcome(tt.status, tt.url), tt.state, region)
		})
	}
}
