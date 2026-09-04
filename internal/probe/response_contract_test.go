package probe

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type responseTransport func(*http.Request) (*http.Response, error)

func (f responseTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestProviderResponseContracts(t *testing.T) {
	const challenge = `<html><title>Just a moment...</title><div id="cf-chl-widget">Checking your browser</div></html>`
	const maintenance = `<html><h1>Temporarily unavailable for maintenance</h1></html>`
	// Minimal, credential-free markers observed on the public pages on 2026-09-04.
	const peacock = `<meta name="application" content="ott-peacock-iceberg"><script id="__NEXT_DATA__" type="application/json">{}</script>`
	const nineNow = `<title>Log in to your account</title><script>{"clientId":"9now-web"}</script><form><input type="email" name="email"></form>`
	for _, tt := range []struct {
		name   string
		check  func(context.Context, *Client) Outcome
		status int
		body   string
		state  State
		region string
	}{
		{"ChatGPT empty JSON", checkChatGPT, 200, "{}", StateParseError, ""},
		{"ChatGPT consent response", checkChatGPT, 200, `{"cookie_consent_required":false}`, StateUnlocked, "us"},
		{"ChatGPT explicit denial", checkChatGPT, 200, `{"unsupported_country":true}`, StateBlocked, "us"},
		{"ChatGPT unknown schema", checkChatGPT, 200, `{"error":"service unavailable"}`, StateParseError, ""},
		{"Abema empty JSON", checkAbema, 200, "{}", StateParseError, ""},
		{"Abema Japan", checkAbema, 200, `{"isoCountryCode":"JP"}`, StateUnlocked, "jp"},
		{"Abema overseas", checkAbema, 200, `{"isoCountryCode":"US"}`, StateRestricted, "us"},
		{"Abema explicit denial", checkAbema, 200, `{"message":"blocked_location"}`, StateBlocked, ""},
		{"TVING empty JSON", checkTving, 200, "{}", StateUnexpected, ""},
		{"TVING geo denial", checkTving, 200, "only available in South Korea", StateBlocked, "kr"},
		{"Peacock challenge", checkPeacock, 200, challenge, StateBanned, ""},
		{"Peacock maintenance", checkPeacock, 200, maintenance, StateUnexpected, ""},
		{"Peacock application page", checkPeacock, 200, peacock, StateUnlocked, "us"},
		{"Peacock throttling", checkPeacock, 429, peacock, StateRateLimited, ""},
		{"Channel 4 challenge", checkChannel4, 200, challenge, StateBanned, ""},
		{"Channel 4 empty response", checkChannel4, 200, "", StateUnexpected, ""},
		{"9Now maintenance", checkNineNow, 200, maintenance, StateUnexpected, ""},
		{"9Now challenge", checkNineNow, 200, challenge, StateBanned, ""},
		{"9Now login form", checkNineNow, 200, nineNow, StateUnlocked, "au"},
		{"9Now geoblock", checkNineNow, 403, "<title>login.nine.com.au | Geoblocked</title>", StateBlocked, "au"},
		{"ITVX missing endpoint", checkITVX, 404, "Not Found", StateUnexpected, ""},
		{"ITVX manifest", checkITVX, 200, "#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=1000000\nstream.m3u8", StateUnlocked, "gb"},
		{"ITVX playlist error", checkITVX, 200, "Playlist is unavailable", StateUnexpected, ""},
		{"ZDF missing endpoint", checkZDF, 404, "Not Found", StateUnexpected, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			client := &Client{HTTP: &http.Client{Transport: responseTransport(func(req *http.Request) (*http.Response, error) {
				status, body := tt.status, tt.body
				if req.URL.Path == "/cdn-cgi/trace" {
					status, body = 200, "loc=US\n"
				}
				return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header), Request: req}, nil
			})}, IPVersion: "4"}
			requireOutcome(t, tt.check(context.Background(), client), tt.state, tt.region)
		})
	}
}
