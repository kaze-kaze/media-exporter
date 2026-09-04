package probe

import (
	"net/http"
	"testing"
)

func TestParseTenPlay(t *testing.T) {
	requireOutcome(t, parseTenPlay([]byte("{\"allow\":true}")), StateUnlocked, "au")
	requireOutcome(t, parseTenPlay([]byte("{\"allow\":false}")), StateBlocked, "au")
	requireOutcome(t, parseTenPlay([]byte("{}")), StateParseError, "")
}

func TestNineNowOutcome(t *testing.T) {
	tests := []struct {
		name   string
		status int
		url    string
		body   string
		state  State
		region string
	}{
		{name: "unrecognized success", status: http.StatusOK, url: "https://login.nine.com.au/", state: StateUnexpected},
		{name: "blocked page", status: http.StatusForbidden, url: "https://login.nine.com.au/", body: "<title>login.nine.com.au | Geoblocked</title>", state: StateBlocked, region: "au"},
		{name: "blocked redirect", status: http.StatusOK, url: "https://login.nine.com.au/geoblock", state: StateBlocked, region: "au"},
		{name: "generic WAF", status: http.StatusForbidden, url: "https://login.nine.com.au/", body: "Access denied", state: StateBanned},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requireOutcome(t, nineNowOutcome(tt.status, tt.url, []byte(tt.body)), tt.state, tt.region)
		})
	}
}
