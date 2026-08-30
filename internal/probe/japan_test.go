package probe

import (
	"net/http"
	"testing"
)

func TestParseNHKPlus(t *testing.T) {
	requireOutcome(t, parseNHKPlus([]byte("{\"country_code\":\"JP\"}")), StateUnlocked, "jp")
	requireOutcome(t, parseNHKPlus([]byte("{\"country_code\":\"US\"}")), StateBlocked, "us")
	requireOutcome(t, parseNHKPlus([]byte("{}")), StateParseError, "")
}

func TestTVerOutcome(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
		state  State
	}{
		{name: "allowed", status: http.StatusOK, body: "{\"project_id\":\"tver-simul-ntv\"}", state: StateUnlocked},
		{name: "regional block", status: http.StatusForbidden, body: "{\"status\":403,\"message\":\"この動画の視聴は許可されていません。\"}", state: StateBlocked},
		{name: "generic WAF", status: http.StatusForbidden, body: "Access denied", state: StateBanned},
		{name: "unknown success", status: http.StatusOK, body: "{}", state: StateUnexpected},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			region := ""
			if tt.state == StateUnlocked || tt.state == StateBlocked {
				region = "jp"
			}
			requireOutcome(t, tverOutcome(tt.status, []byte(tt.body)), tt.state, region)
		})
	}
}

func TestParseDMMTV(t *testing.T) {
	tests := []struct {
		name  string
		body  string
		state State
	}{
		{name: "foreign block", body: "{\"is_blocked\":true,\"block_status\":\"FOREIGN\"}", state: StateBlocked},
		{name: "geo passed", body: "{\"is_blocked\":false,\"block_status\":\"UNAUTHORIZED\"}", state: StateUnlocked},
		{name: "missing status", body: "{}", state: StateParseError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			region := ""
			if tt.state == StateUnlocked || tt.state == StateBlocked {
				region = "jp"
			}
			requireOutcome(t, parseDMMTV([]byte(tt.body)), tt.state, region)
		})
	}
}

func TestParseFOD(t *testing.T) {
	requireOutcome(t, parseFOD([]byte("<?xml version=\"1.0\"?><RESULT><FLAG TYPE=\"true\" /></RESULT>")), StateUnlocked, "jp")
	requireOutcome(t, parseFOD([]byte("<?xml version=\"1.0\"?><RESULT><FLAG TYPE=\"false\" /></RESULT>")), StateBlocked, "jp")
	requireOutcome(t, parseFOD([]byte("<RESULT></RESULT>")), StateParseError, "")
}
