package probe

import (
	"context"
	"fmt"
	"net/http"
	"strings"
)

func oceaniaProbes() []Probe {
	return []Probe{
		{ID: "abc_iview", Name: "ABC iview", Groups: []string{"oceania"}, IPv4: true, IPv6: false, Check: checkABCiView},
		{ID: "sbs_on_demand", Name: "SBS on Demand", Groups: []string{"oceania"}, IPv4: true, IPv6: false, Check: checkSBSOnDemand},
	}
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
