package probe

import (
	"net/http"
	"testing"
)

func TestMyVideoOutcome(t *testing.T) {
	tests := []struct {
		name   string
		status int
		url    string
		state  State
		region string
	}{
		{name: "allowed", status: http.StatusOK, url: "https://www.myvideo.net.tw/login.do", state: StateUnlocked, region: "tw"},
		{name: "blocked redirect", status: http.StatusOK, url: "https://www.myvideo.net.tw/serviceAreaBlock.do", state: StateBlocked, region: "tw"},
		{name: "WAF", status: http.StatusForbidden, url: "https://www.myvideo.net.tw/login.do", state: StateBanned},
		{name: "wrong host", status: http.StatusOK, url: "https://example.com/", state: StateParseError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requireOutcome(t, myVideoOutcome(tt.status, tt.url), tt.state, tt.region)
		})
	}
}

func TestParseFridayVideo(t *testing.T) {
	requireOutcome(t, parseFridayVideo([]byte("{\"code\":\"0000\"}")), StateUnlocked, "tw")
	requireOutcome(t, parseFridayVideo([]byte("{\"code\":\"1006\"}")), StateBlocked, "tw")
	requireOutcome(t, parseFridayVideo([]byte("{}")), StateParseError, "")
}
