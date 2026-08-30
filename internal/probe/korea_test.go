package probe

import "testing"

func TestParseKBSDomestic(t *testing.T) {
	requireOutcome(t, parseKBSDomestic([]byte("ipck = JSON.parse('{\\\"Domestic\\\": true}');")), StateUnlocked, "kr")
	requireOutcome(t, parseKBSDomestic([]byte("ipck = JSON.parse('{\\\"Domestic\\\": false}');")), StateBlocked, "kr")
	requireOutcome(t, parseKBSDomestic([]byte("<html></html>")), StateParseError, "")
}
