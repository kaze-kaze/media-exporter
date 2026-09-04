package probe

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

var cbcCountryPattern = regexp.MustCompile(`(?i)"country"\s*:\s*"([A-Z]{2})"`)

func northAmericaProbes() []Probe {
	return []Probe{
		{ID: "hulu", Name: "Hulu", Groups: []string{"north-america"}, IPv4: true, IPv6: false, Check: checkHulu},
		{ID: "peacock", Name: "Peacock", Groups: []string{"north-america"}, IPv4: true, IPv6: true, Check: checkPeacock},
		{ID: "philo", Name: "Philo", Groups: []string{"north-america"}, IPv4: true, IPv6: false, Check: checkPhilo},
		{ID: "sling_tv", Name: "Sling TV", Groups: []string{"north-america"}, IPv4: true, IPv6: false, Check: checkSlingTV},
		{ID: "cbc_gem", Name: "CBC Gem", Groups: []string{"north-america"}, IPv4: true, IPv6: false, Check: checkCBCGem},
	}
}

func checkPhilo(ctx context.Context, client *Client) Outcome {
	resp, err := client.Get(ctx, "https://content-us-east-2-fastly-b.www.philo.com/geo", map[string]string{"Accept": "application/json"})
	if err != nil {
		return Failure(err)
	}
	if outcome, ok := statusOutcome(resp.StatusCode); ok {
		return outcome
	}
	if resp.StatusCode == http.StatusForbidden {
		return Outcome{State: StateBanned, Info: "HTTP 403"}
	}
	return parsePhilo(resp.Body)
}

func parsePhilo(body []byte) Outcome {
	var value struct {
		Status  string `json:"status"`
		Country string `json:"country"`
	}
	if outcome := decodeJSON(body, &value); outcome.State != "" {
		return outcome
	}
	region := normalizeNorthAmericaCountry(value.Country)
	if region == "" {
		return ParseFailure(fmt.Errorf("Philo country is missing"))
	}
	switch strings.ToUpper(strings.TrimSpace(value.Status)) {
	case "SUCCESS":
		if region == "us" {
			return Outcome{State: StateUnlocked, Region: region}
		}
		return Outcome{State: StateBlocked, Region: region}
	case "FAIL", "FAILED":
		return Outcome{State: StateBlocked, Region: region}
	default:
		return Unexpected(fmt.Sprintf("unexpected Philo status %q", value.Status))
	}
}

func checkSlingTV(ctx context.Context, client *Client) Outcome {
	resp, err := client.Get(ctx, "https://p-geo.movetv.com/geo", map[string]string{"Accept": "application/json"})
	if err != nil {
		return Failure(err)
	}
	if outcome, ok := statusOutcome(resp.StatusCode); ok {
		return outcome
	}
	if resp.StatusCode == http.StatusForbidden {
		return Outcome{State: StateBanned, Info: "HTTP 403"}
	}
	return parseSlingTV(resp.Body)
}

func parseSlingTV(body []byte) Outcome {
	var value struct {
		Country         string `json:"country"`
		IPRestricted    *bool  `json:"ip_restricted"`
		PlaybackAllowed *bool  `json:"playback_allowed"`
		AccessAllowed   *bool  `json:"access_allowed"`
		IPAllowed       *bool  `json:"ip_allowed"`
	}
	if outcome := decodeJSON(body, &value); outcome.State != "" {
		return outcome
	}
	region := normalizeNorthAmericaCountry(value.Country)
	if region == "" {
		return ParseFailure(fmt.Errorf("Sling TV country is missing"))
	}
	if boolIsTrue(value.IPRestricted) || boolIsFalse(value.PlaybackAllowed) || boolIsFalse(value.AccessAllowed) || boolIsFalse(value.IPAllowed) {
		return Outcome{State: StateBlocked, Region: region}
	}
	if region == "us" {
		return Outcome{State: StateUnlocked, Region: region}
	}
	return Outcome{State: StateBlocked, Region: region}
}

func checkCBCGem(ctx context.Context, client *Client) Outcome {
	resp, err := client.Get(ctx, "https://www.cbc.ca/g/stats/js/cbc-stats-top.js", map[string]string{"Accept-Language": "en-CA,en;q=0.9"})
	if err != nil {
		return Failure(err)
	}
	if outcome, ok := statusOutcome(resp.StatusCode); ok {
		return outcome
	}
	if resp.StatusCode == http.StatusForbidden {
		return Outcome{State: StateBanned, Info: "HTTP 403"}
	}
	return parseCBCGem(resp.Body)
}

func parseCBCGem(body []byte) Outcome {
	marker := []byte("CBC.APP.SC.LOCALGEO=JSON.parse('")
	index := strings.Index(string(body), string(marker))
	if index < 0 {
		return ParseFailure(fmt.Errorf("CBC geolocation payload is missing"))
	}
	match := cbcCountryPattern.FindSubmatch(body[index+len(marker):])
	if len(match) < 2 {
		return ParseFailure(fmt.Errorf("CBC country is missing"))
	}
	region := strings.ToLower(string(match[1]))
	if region == "ca" {
		return Outcome{State: StateUnlocked, Region: region}
	}
	return Outcome{State: StateBlocked, Region: region}
}

func normalizeNorthAmericaCountry(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "us", "usa":
		return "us"
	case "ca", "can":
		return "ca"
	case "mx", "mex":
		return "mx"
	default:
		return strings.ToLower(strings.TrimSpace(value))
	}
}

func checkHulu(ctx context.Context, client *Client) Outcome {
	page, err := client.Get(ctx, "https://www.hulu.com", map[string]string{
		"Accept-Language": "en-US,en;q=0.9",
		"Cache-Control":   "no-cache",
	})
	if err != nil {
		return Failure(err)
	}
	if page.StatusCode == http.StatusTooManyRequests {
		return Outcome{State: StateRateLimited, Info: "HTTP 429"}
	}
	if page.StatusCode == http.StatusNotAcceptable {
		return Outcome{State: StateBanned, Info: "HTTP 406"}
	}
	if page.StatusCode == http.StatusForbidden || page.StatusCode == http.StatusUnavailableForLegalReasons || bodyContains(page.Body, "GEO_BLOCKED") {
		return Outcome{State: StateBlocked}
	}
	if page.StatusCode != http.StatusOK {
		return Unexpected(fmt.Sprintf("unexpected Hulu page response: HTTP %d", page.StatusCode))
	}

	auth, err := client.PostForm(ctx, "https://auth.hulu.com/v4/web/password/authenticate", url.Values{
		"user_email": {""},
		"password":   {""},
		"scenario":   {"web_password_login"},
	}, map[string]string{
		"Accept":          "application/json",
		"Accept-Language": "en-US,en;q=0.9",
		"Origin":          "https://www.hulu.com",
		"Referer":         "https://www.hulu.com/welcome",
	})
	if err != nil {
		return Failure(err)
	}
	if auth.StatusCode == http.StatusTooManyRequests {
		return Outcome{State: StateRateLimited, Info: "HTTP 429"}
	}
	if auth.StatusCode == http.StatusNotAcceptable {
		return Outcome{State: StateBanned, Info: "HTTP 406"}
	}
	if bodyContains(auth.Body, "GEO_BLOCKED") {
		return Outcome{State: StateBlocked}
	}
	if bodyContains(auth.Body, "LOGIN_FORBIDDEN", "LOGIN_BAD_REQUEST", "Your login is invalid") {
		return Outcome{State: StateUnlocked, Region: "us"}
	}
	return Unexpected(fmt.Sprintf("unexpected Hulu auth response: HTTP %d", auth.StatusCode))
}

func checkPeacock(ctx context.Context, client *Client) Outcome {
	resp, err := client.Get(ctx, "https://www.peacocktv.com/", map[string]string{"Accept-Language": "en-US,en;q=0.9"})
	if err != nil {
		return Failure(err)
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		return Outcome{State: StateRateLimited, Info: "HTTP 429"}
	}
	if isChallengePage(resp.Body) {
		return Outcome{State: StateBanned, Info: "WAF"}
	}
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusUnavailableForLegalReasons || strings.Contains(strings.ToLower(resp.FinalURL), "unavailable") {
		return Outcome{State: StateBlocked}
	}
	pageURL, parseErr := url.Parse(resp.FinalURL)
	if resp.StatusCode == http.StatusOK && parseErr == nil && pageURL.Hostname() == "www.peacocktv.com" &&
		bodyContains(resp.Body, "ott-peacock-iceberg") && bodyContains(resp.Body, `id="__NEXT_DATA__"`) {
		return Outcome{State: StateUnlocked, Region: "us"}
	}
	return Unexpected(fmt.Sprintf("unexpected Peacock response: HTTP %d", resp.StatusCode))
}
