package probe

import "testing"

func requireOutcome(t *testing.T, got Outcome, state State, region string) {
	t.Helper()
	if got.State != state || got.Region != region {
		t.Fatalf("outcome = {state:%q region:%q info:%q err:%v}, want {state:%q region:%q}", got.State, got.Region, got.Info, got.Err, state, region)
	}
}
