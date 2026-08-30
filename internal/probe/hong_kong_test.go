package probe

import (
	"net/http"
	"testing"
)

func TestHOYTVOutcome(t *testing.T) {
	requireOutcome(t, hoyTVOutcome(http.StatusOK, []byte("#EXTM3U\n#EXT-X-VERSION:3")), StateUnlocked, "hk")
	requireOutcome(t, hoyTVOutcome(http.StatusForbidden, nil), StateBlocked, "hk")
	requireOutcome(t, hoyTVOutcome(http.StatusOK, []byte("<html></html>")), StateParseError, "")
}
