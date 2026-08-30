package probe

import "testing"

func TestParseBilibiliSEA(t *testing.T) {
	requireOutcome(t, parseBilibiliSEA([]byte("{\"code\":0,\"message\":\"success\"}")), StateUnlocked, "sea")
	requireOutcome(t, parseBilibiliSEA([]byte("{\"code\":10004001,\"message\":\"10004001\"}")), StateBlocked, "sea")
	requireOutcome(t, parseBilibiliSEA([]byte("{\"code\":500,\"message\":\"internal error\"}")), StateUnexpected, "")
	requireOutcome(t, parseBilibiliSEA([]byte("{}")), StateParseError, "")
}
