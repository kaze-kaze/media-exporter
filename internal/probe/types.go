package probe

import (
	"context"
	"errors"
	"net"
	"net/url"
	"regexp"
	"strings"
	"time"
)

type State string

const (
	StateUnlocked     State = "unlocked"
	StateRestricted   State = "restricted"
	StateBlocked      State = "blocked"
	StateBanned       State = "banned"
	StateRateLimited  State = "rate_limited"
	StateTimeout      State = "timeout"
	StateNetworkError State = "network_error"
	StateParseError   State = "parse_error"
	StateUnexpected   State = "unexpected"
	StateUnsupported  State = "unsupported"
)

type ErrorKind string

const (
	ErrorNone        ErrorKind = ""
	ErrorTimeout     ErrorKind = "timeout"
	ErrorDNS         ErrorKind = "dns"
	ErrorNetwork     ErrorKind = "network"
	ErrorParse       ErrorKind = "parse"
	ErrorUnexpected  ErrorKind = "unexpected"
	ErrorUnsupported ErrorKind = "unsupported"
)

type Outcome struct {
	State     State
	Region    string
	Info      string
	ErrorKind ErrorKind
	Err       error
}

type Result struct {
	Service    string
	Name       string
	ProbeGroup string
	IPVersion  string
	State      State
	Region     string
	Info       string
	ErrorKind  ErrorKind
	Error      string
	Duration   time.Duration
	Timestamp  time.Time

	// FailureStreak counts consecutive failures. The runner fills it in.
	FailureStreak int
}

type Probe struct {
	ID     string
	Name   string
	Groups []string
	IPv4   bool
	IPv6   bool
	Check  func(context.Context, *Client) Outcome
}

func (p Probe) Supports(ipVersion string) bool {
	return (ipVersion == "4" && p.IPv4) || (ipVersion == "6" && p.IPv6)
}

// Group returns the catalog group exported as the probe_group metric label.
// Built-in catalog probes are required to belong to exactly one group.
func (p Probe) Group() string {
	if len(p.Groups) == 0 {
		return ""
	}
	return p.Groups[0]
}

func Execute(ctx context.Context, p Probe, ipVersion string, timeout time.Duration) Result {
	started := time.Now()
	result := Result{
		Service:    p.ID,
		Name:       p.Name,
		ProbeGroup: p.Group(),
		IPVersion:  ipVersion,
		Timestamp:  started,
	}
	if !p.Supports(ipVersion) {
		result.State = StateUnsupported
		result.ErrorKind = ErrorUnsupported
		result.Info = "IP version is not supported by this provider"
		return result
	}

	checkCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	client := NewClient(ipVersion, timeout)
	defer client.HTTP.CloseIdleConnections()
	outcome := p.Check(checkCtx, client)
	result.Duration = time.Since(started)
	result.State = outcome.State
	result.Region = sanitizeRegion(outcome.Region)
	result.Info = sanitizeInfo(outcome.Info)
	result.ErrorKind = outcome.ErrorKind
	if outcome.Err != nil {
		result.Error = errorText(outcome.Err)
	}
	if result.State == "" {
		result.State = StateUnexpected
		result.ErrorKind = ErrorUnexpected
	}
	return result
}

func Failure(err error) Outcome {
	if err == nil {
		return Outcome{State: StateUnexpected, ErrorKind: ErrorUnexpected}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return Outcome{State: StateTimeout, ErrorKind: ErrorTimeout, Err: err}
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return Outcome{State: StateTimeout, ErrorKind: ErrorTimeout, Err: err}
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return Outcome{State: StateNetworkError, ErrorKind: ErrorDNS, Err: err}
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return Outcome{State: StateNetworkError, ErrorKind: ErrorNetwork, Err: err}
	}
	return Outcome{State: StateNetworkError, ErrorKind: ErrorNetwork, Err: err}
}

func ParseFailure(err error) Outcome {
	return Outcome{State: StateParseError, ErrorKind: ErrorParse, Err: err}
}

func Unexpected(info string) Outcome {
	return Outcome{State: StateUnexpected, ErrorKind: ErrorUnexpected, Info: info}
}

func (r Result) ProbeSucceeded() bool {
	switch r.State {
	case StateUnlocked, StateRestricted, StateBlocked, StateBanned, StateRateLimited:
		return true
	default:
		return false
	}
}

// Failed reports whether the provider definitively refused the service.
func (r Result) Failed() bool {
	switch r.State {
	case StateRestricted, StateBlocked, StateBanned:
		return true
	default:
		return false
	}
}

// Inconclusive reports whether the probe ended without learning anything about
// the service and may do better on another try. Rate limiting is left out:
// asking again right away only makes it worse.
func (r Result) Inconclusive() bool {
	switch r.State {
	case StateTimeout, StateNetworkError, StateParseError, StateUnexpected:
		return true
	default:
		return false
	}
}

// regionPattern matches every region label the probe catalog produces: a
// two-letter country code, "sea", "tor", or "t1". Regions taken from provider
// responses are dropped unless they match, because they reach /metrics as a
// Prometheus label value.
var regionPattern = regexp.MustCompile(`^[a-z0-9-]{1,16}$`)

func sanitizeRegion(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if !regionPattern.MatchString(value) {
		return ""
	}
	return value
}

// localAddress matches the local end of a connection in errors such as
// "read tcp 192.0.2.1:40000->198.51.100.7:443: connection reset by peer".
var localAddress = regexp.MustCompile(`\S+->`)

// errorText is the reason of an error without the requested URL, which may be
// too long to leave room for it, and without the server's own address.
func errorText(err error) string {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		err = urlErr.Err
	}
	return sanitizeInfo(localAddress.ReplaceAllString(err.Error(), ""))
}

func sanitizeInfo(value string) string {
	value = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, value)
	value = strings.Join(strings.Fields(value), " ")
	if len(value) > 240 {
		value = value[:240]
	}
	return value
}
