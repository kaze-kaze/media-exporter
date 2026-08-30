package probe

import "testing"

func TestDisneySupportedPattern(t *testing.T) {
	match := disneySupportedPattern.FindSubmatch([]byte(`{"inSupportedLocation": true}`))
	if len(match) != 2 || string(match[1]) != "true" {
		t.Fatalf("unexpected match: %q", match)
	}
}
