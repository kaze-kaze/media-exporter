package probe

import (
	"context"
	"errors"
	"net"
	"net/url"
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

func TestInconclusive(t *testing.T) {
	for state, want := range map[State]bool{
		StateTimeout: true, StateNetworkError: true, StateParseError: true, StateUnexpected: true,
		StateUnlocked: false, StateRestricted: false, StateBlocked: false, StateBanned: false,
		StateRateLimited: false, StateUnsupported: false,
	} {
		if got := (Result{State: state}).Inconclusive(); got != want {
			t.Errorf("Inconclusive(%s) = %t, want %t", state, got, want)
		}
	}
}

// Errors reach the log. They must give the reason even after a long URL, and
// must not contain the server's own address.
func TestExecuteErrorNamesTheReasonOnly(t *testing.T) {
	reset := &url.Error{Op: "Get", URL: "https://example.com/?" + strings.Repeat("a", 212), Err: &net.OpError{
		Op: "read", Net: "tcp",
		Source: &net.TCPAddr{IP: net.ParseIP("192.0.2.1"), Port: 40000},
		Addr:   &net.TCPAddr{IP: net.ParseIP("198.51.100.7"), Port: 443},
		Err:    errors.New("connection reset by peer"),
	}}
	lookup := &url.Error{Op: "Get", URL: "https://example.com/", Err: &net.OpError{Op: "dial", Net: "tcp4", Err: &net.DNSError{
		Name: "example.com", Server: "198.51.100.53:53", IsTimeout: true,
		Err: "read udp [2001:db8::1]:40000->[2001:db8::53]:53: i/o timeout",
	}}}
	for _, tt := range []struct {
		err  error
		want string
	}{
		{reset, "read tcp 198.51.100.7:443: connection reset by peer"},
		{lookup, "dial tcp4: lookup example.com on 198.51.100.53:53: read udp [2001:db8::53]:53: i/o timeout"},
		{errors.New("prime video territory is missing: HTTP 503"), "prime video territory is missing: HTTP 503"},
	} {
		got := Execute(context.Background(), Probe{ID: "test", IPv4: true,
			Check: func(context.Context, *Client) Outcome { return Failure(tt.err) },
		}, "4", time.Second).Error
		if got != tt.want {
			t.Errorf("error = %q, want %q", got, tt.want)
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
