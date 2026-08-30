package probe

import (
	"context"
	"strings"
	"testing"
	"time"
)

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

func TestExecuteDropsUnexpectedRegion(t *testing.T) {
	for _, tt := range []struct {
		name   string
		region string
		want   string
	}{
		{name: "country code", region: " US ", want: "us"},
		{name: "catalog value", region: "sea", want: "sea"},
		{name: "provider prose", region: "United States", want: ""},
		{name: "oversized payload", region: strings.Repeat("a", 100000), want: ""},
		{name: "exposition metacharacters", region: `"} evil_metric{x="1`, want: ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			result := Execute(context.Background(), Probe{
				ID: "test", Name: "Test", Groups: []string{"global"}, IPv4: true,
				Check: func(context.Context, *Client) Outcome {
					return Outcome{State: StateBlocked, Region: tt.region}
				},
			}, "4", time.Second)
			if result.ProbeGroup != "global" {
				t.Fatalf("probe group = %q, want global", result.ProbeGroup)
			}
			if result.Region != tt.want {
				t.Fatalf("region = %q, want %q", result.Region, tt.want)
			}
			if result.State != StateBlocked {
				t.Fatalf("state = %q, want %q; sanitizing the region must not change classification", result.State, StateBlocked)
			}
		})
	}
}
