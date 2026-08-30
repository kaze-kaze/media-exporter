package probe

import "testing"

func TestProbeSucceeded(t *testing.T) {
	for _, state := range []State{StateUnlocked, StateRestricted, StateBlocked, StateBanned, StateRateLimited} {
		if !((Result{State: state}).ProbeSucceeded()) {
			t.Fatalf("state %q should be definitive", state)
		}
	}
	for _, state := range []State{StateTimeout, StateNetworkError, StateParseError, StateUnexpected, StateUnsupported} {
		if (Result{State: state}).ProbeSucceeded() {
			t.Fatalf("state %q should not be successful", state)
		}
	}
}
