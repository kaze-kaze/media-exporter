package probe

import (
	"context"
	"fmt"
	"net/http"
)

func taiwanProbes() []Probe {
	return []Probe{
		{ID: "hami_video", Name: "Hami Video", Groups: []string{"taiwan"}, IPv4: true, IPv6: false, Check: checkHamiVideo},
		{ID: "ofiii", Name: "Ofiii", Groups: []string{"taiwan"}, IPv4: true, IPv6: false, Check: checkOfiii},
	}
}

func checkHamiVideo(ctx context.Context, client *Client) Outcome {
	resp, err := client.Get(ctx, "https://hamivideo.hinet.net/api/play.do?id=OTT_VOD_0000249064&freeProduct=1", nil)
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
		Code string `json:"code"`
	}
	if outcome := decodeJSON(resp.Body, &value); outcome.State != "" {
		return outcome
	}
	switch value.Code {
	case "06001-107":
		return Outcome{State: StateUnlocked, Region: "tw"}
	case "06001-106":
		return Outcome{State: StateBlocked, Region: "tw"}
	default:
		return Unexpected(fmt.Sprintf("unexpected Hami Video response code %q", value.Code))
	}
}

func checkOfiii(ctx context.Context, client *Client) Outcome {
	target := "https://cdi.ofiii.com/ofiii_cdi/video/urls?device_type=pc&device_id=b4e377ac-8870-43a4-957a-07f95549a03d&media_type=comic&asset_id=vod68157-020020M001&project_num=OFWEB00&puid=dcafe020-e335-49fb-b9c7-52bd9a15c305"
	resp, err := client.Get(ctx, target, nil)
	if err != nil {
		return Failure(err)
	}
	switch resp.StatusCode {
	case http.StatusOK:
		return Outcome{State: StateUnlocked, Region: "tw"}
	case http.StatusBadRequest, http.StatusForbidden, http.StatusUnavailableForLegalReasons:
		return Outcome{State: StateBlocked, Region: "tw"}
	case http.StatusTooManyRequests:
		return Outcome{State: StateRateLimited, Info: "HTTP 429"}
	default:
		return Unexpected(fmt.Sprintf("unexpected Ofiii response: HTTP %d", resp.StatusCode))
	}
}
