package geo

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type testTransport func(*http.Request) (*http.Response, error)

func (f testTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func testResponse(req *http.Request, status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header), Request: req}
}

func TestDetectorFallsBackAfterTimeout(t *testing.T) {
	calls := 0
	client := &http.Client{Transport: testTransport(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.URL.Host == "www.cloudflare.com" {
			<-req.Context().Done()
			return nil, req.Context().Err()
		}
		if err := req.Context().Err(); err != nil {
			return nil, err
		}
		return testResponse(req, 200, `{"country_code":"JP"}`), nil
	})}
	result, err := NewDetector(20*time.Millisecond).detect(context.Background(), client)
	if err != nil || !result.Available || result.Country != "JP" || result.Source != "ip.sb" || calls != 2 {
		t.Fatalf("fallback result=%+v calls=%d err=%v", result, calls, err)
	}
}

func TestDetectorSeparatesConnectivityFromCountry(t *testing.T) {
	for _, tt := range []struct {
		name       string
		status     int
		body       string
		networkErr error
		available  bool
	}{
		{name: "missing country", status: 200, body: "{}", available: true},
		{name: "geo endpoints deny access", status: 403, body: "Access denied", available: true},
		{name: "no route", networkErr: errors.New("network unreachable")},
	} {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			client := &http.Client{Transport: testTransport(func(req *http.Request) (*http.Response, error) {
				calls++
				if tt.networkErr != nil {
					return nil, tt.networkErr
				}
				return testResponse(req, tt.status, tt.body), nil
			})}
			result, err := NewDetector(time.Second).detect(context.Background(), client)
			if err == nil || result.Available != tt.available || result.Country != "" || calls != 3 {
				t.Fatalf("result=%+v calls=%d err=%v", result, calls, err)
			}
		})
	}
}

func TestDetectorStopsWhenParentIsCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	client := &http.Client{Transport: testTransport(func(req *http.Request) (*http.Response, error) {
		t.Error("canceled detection issued a request")
		return nil, req.Context().Err()
	})}
	if _, err := NewDetector(time.Second).detect(ctx, client); !errors.Is(err, context.Canceled) {
		t.Fatalf("error=%v, want context.Canceled", err)
	}
}

func TestPublicIPv4(t *testing.T) {
	for _, tt := range []struct {
		name       string
		status     int
		body       string
		networkErr error
		want       string
	}{
		{name: "IPv4", status: 200, body: "fl=1\nip=192.0.2.1\nloc=JP\n", want: "192.0.2.1"},
		{name: "IPv6", status: 200, body: "ip=2001:db8::1\n"},
		{name: "missing", status: 200, body: "<html></html>"},
		{name: "denied", status: 403, body: "ip=192.0.2.1\n"},
		{name: "no route", networkErr: errors.New("network unreachable")},
	} {
		t.Run(tt.name, func(t *testing.T) {
			client := &http.Client{Transport: testTransport(func(req *http.Request) (*http.Response, error) {
				if req.URL.String() != "https://www.cloudflare.com/cdn-cgi/trace" {
					t.Errorf("unexpected request to %s", req.URL)
				}
				if tt.networkErr != nil {
					return nil, tt.networkErr
				}
				return testResponse(req, tt.status, tt.body), nil
			})}
			addr, err := publicIPv4(context.Background(), client)
			if tt.want == "" {
				if err == nil {
					t.Fatalf("accepted %v", addr)
				}
				return
			}
			if err != nil || addr.String() != tt.want {
				t.Fatalf("addr=%v err=%v, want %s", addr, err, tt.want)
			}
		})
	}
}
