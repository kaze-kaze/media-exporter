package probe

import (
	"context"
	"fmt"
	"net/http"
	"strings"
)

func hongKongProbes() []Probe {
	return []Probe{
		{ID: "mytvsuper", Name: "MyTVSuper", Groups: []string{"hong-kong"}, IPv4: true, IPv6: false, Check: checkMyTVSuper},
		{ID: "viutv", Name: "ViuTV", Groups: []string{"hong-kong"}, IPv4: true, IPv6: false, Check: checkViuTV},
	}
}

func checkMyTVSuper(ctx context.Context, client *Client) Outcome {
	resp, err := client.Get(ctx, "https://www.mytvsuper.com/api/auth/getSession/self/", map[string]string{"Accept": "application/json"})
	if err != nil {
		return Failure(err)
	}
	if outcome, ok := statusOutcome(resp.StatusCode); ok {
		return outcome
	}
	if resp.StatusCode == http.StatusForbidden {
		return Outcome{State: StateBanned, Info: "HTTP 403"}
	}
	var value struct {
		Region           int    `json:"region"`
		CountryCode      string `json:"country_code"`
		SupportedCountry bool   `json:"supported_country"`
	}
	if outcome := decodeJSON(resp.Body, &value); outcome.State != "" {
		return outcome
	}
	region := strings.ToLower(value.CountryCode)
	if value.Region == 1 && strings.EqualFold(value.CountryCode, "HK") {
		return Outcome{State: StateUnlocked, Region: "hk"}
	}
	if value.CountryCode != "" {
		return Outcome{State: StateBlocked, Region: region}
	}
	return Unexpected(fmt.Sprintf("unexpected MyTVSuper response: HTTP %d", resp.StatusCode))
}

func checkViuTV(ctx context.Context, client *Client) Outcome {
	payload := `{"callerReferenceNo":"20210726112323","contentId":"099","contentType":"Channel","channelno":"099","mode":"prod","deviceId":"29b3cb117a635d5b56","deviceType":"ANDROID_WEB"}`
	resp, err := client.PostJSON(ctx, "https://api.viu.now.com/p8/3/getLiveURL", payload, nil)
	if err != nil {
		return Failure(err)
	}
	if outcome, ok := statusOutcome(resp.StatusCode); ok {
		return outcome
	}
	if resp.StatusCode == http.StatusForbidden {
		return Outcome{State: StateBanned, Info: "HTTP 403"}
	}
	var value struct {
		ResponseCode string `json:"responseCode"`
	}
	if outcome := decodeJSON(resp.Body, &value); outcome.State != "" {
		return outcome
	}
	switch strings.ToUpper(value.ResponseCode) {
	case "SUCCESS":
		return Outcome{State: StateUnlocked, Region: "hk"}
	case "GEO_CHECK_FAIL":
		return Outcome{State: StateBlocked, Region: "hk"}
	default:
		return Unexpected(fmt.Sprintf("unexpected ViuTV response code %q", value.ResponseCode))
	}
}
