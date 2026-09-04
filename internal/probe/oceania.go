package probe

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

func oceaniaProbes() []Probe {
	return []Probe{
		{ID: "abc_iview", Name: "ABC iview", Groups: []string{"oceania"}, IPv4: true, IPv6: false, Check: checkABCiView},
		{ID: "sbs_on_demand", Name: "SBS on Demand", Groups: []string{"oceania"}, IPv4: true, IPv6: false, Check: checkSBSOnDemand},
		{ID: "ten_play", Name: "10 Play", Groups: []string{"oceania"}, IPv4: true, IPv6: false, Check: checkTenPlay},
		{ID: "nine_now", Name: "9Now", Groups: []string{"oceania"}, IPv4: true, IPv6: true, Check: checkNineNow},
	}
}

func checkTenPlay(ctx context.Context, client *Client) Outcome {
	resp, err := client.Get(ctx, "https://e410fasadvz.global.ssl.fastly.net/geo", map[string]string{"Accept": "application/json"})
	if err != nil {
		return Failure(err)
	}
	if outcome, ok := statusOutcome(resp.StatusCode); ok {
		return outcome
	}
	if resp.StatusCode == http.StatusForbidden {
		return Outcome{State: StateBanned, Info: "HTTP 403"}
	}
	return parseTenPlay(resp.Body)
}

func parseTenPlay(body []byte) Outcome {
	var value struct {
		Allow *bool `json:"allow"`
	}
	if outcome := decodeJSON(body, &value); outcome.State != "" {
		return outcome
	}
	if value.Allow == nil {
		return ParseFailure(fmt.Errorf("10 Play allowance flag is missing"))
	}
	if *value.Allow {
		return Outcome{State: StateUnlocked, Region: "au"}
	}
	return Outcome{State: StateBlocked, Region: "au"}
}

func checkNineNow(ctx context.Context, client *Client) Outcome {
	resp, err := client.Get(ctx, "https://login.nine.com.au", map[string]string{"Accept-Language": "en-AU,en;q=0.9"})
	if err != nil {
		return Failure(err)
	}
	return nineNowOutcome(resp.StatusCode, resp.FinalURL, resp.Body)
}

func nineNowOutcome(status int, finalURL string, body []byte) Outcome {
	if status == http.StatusTooManyRequests {
		return Outcome{State: StateRateLimited, Info: "HTTP 429"}
	}
	if status == http.StatusUnavailableForLegalReasons || strings.Contains(strings.ToLower(finalURL), "geoblock") || bodyContains(body, "geoblocked", "outside australia") {
		return Outcome{State: StateBlocked, Region: "au"}
	}
	if status == http.StatusForbidden {
		return Outcome{State: StateBanned, Info: "HTTP 403"}
	}
	if isChallengePage(body) {
		return Outcome{State: StateBanned, Info: "WAF"}
	}
	pageURL, err := url.Parse(finalURL)
	if status == http.StatusOK && err == nil && pageURL.Hostname() == "login.nine.com.au" &&
		bodyContains(body, `"clientId":"9now-web"`) && bodyContains(body, "<form") && bodyContains(body, `name="email"`) {
		return Outcome{State: StateUnlocked, Region: "au"}
	}
	return Unexpected(fmt.Sprintf("unexpected 9Now response: HTTP %d", status))
}

func checkABCiView(ctx context.Context, client *Client) Outcome {
	target := "https://api.iview.abc.net.au/v2/show/abc-kids-live-stream/video/LS1604H001S00?embed=highlightVideo,selectedSeries"
	resp, err := client.Get(ctx, target, map[string]string{"Accept-Language": "en-AU,en;q=0.9"})
	if err != nil {
		return Failure(err)
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		return Outcome{State: StateRateLimited, Info: "HTTP 429"}
	}
	if resp.StatusCode == http.StatusUnavailableForLegalReasons || bodyContains(resp.Body, "unavailable outside Australia") {
		return Outcome{State: StateBlocked, Region: "au"}
	}
	if resp.StatusCode == http.StatusOK {
		return Outcome{State: StateUnlocked, Region: "au"}
	}
	return Unexpected(fmt.Sprintf("unexpected ABC iview response: HTTP %d", resp.StatusCode))
}

func checkSBSOnDemand(ctx context.Context, client *Client) Outcome {
	resp, err := client.Get(ctx, "https://www.sbs.com.au/api/v3/network?context=odwebsite", nil)
	if err != nil {
		return Failure(err)
	}
	if outcome, ok := statusOutcome(resp.StatusCode); ok {
		return outcome
	}
	var value struct {
		Get struct {
			Response struct {
				CountryCode string `json:"country_code"`
			} `json:"response"`
		} `json:"get"`
	}
	if outcome := decodeJSON(resp.Body, &value); outcome.State != "" {
		return outcome
	}
	region := strings.ToLower(value.Get.Response.CountryCode)
	if strings.EqualFold(value.Get.Response.CountryCode, "AU") {
		return Outcome{State: StateUnlocked, Region: "au"}
	}
	if region != "" {
		return Outcome{State: StateBlocked, Region: region}
	}
	return ParseFailure(fmt.Errorf("SBS country code is missing"))
}
