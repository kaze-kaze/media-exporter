package probe

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

func taiwanProbes() []Probe {
	return []Probe{
		{ID: "hami_video", Name: "Hami Video", Groups: []string{"taiwan"}, IPv4: true, IPv6: false, Check: checkHamiVideo},
		{ID: "ofiii", Name: "Ofiii", Groups: []string{"taiwan"}, IPv4: true, IPv6: false, Check: checkOfiii},
		{ID: "kktv", Name: "KKTV", Groups: []string{"taiwan"}, IPv4: true, IPv6: false, Check: checkKKTV},
		{ID: "myvideo", Name: "MyVideo", Groups: []string{"taiwan"}, IPv4: true, IPv6: false, Check: checkMyVideo},
		{ID: "friday_video", Name: "Friday Video", Groups: []string{"taiwan"}, IPv4: true, IPv6: false, Check: checkFridayVideo},
	}
}

func checkKKTV(ctx context.Context, client *Client) Outcome {
	resp, err := client.Get(ctx, "https://api.kktv.me/v3/ipcheck", map[string]string{"Accept": "application/json"})
	if err != nil {
		return Failure(err)
	}
	if outcome, ok := statusOutcome(resp.StatusCode); ok {
		return outcome
	}
	if resp.StatusCode == http.StatusForbidden {
		return Outcome{State: StateBanned, Info: "HTTP 403"}
	}
	return parseKKTV(resp.Body)
}

func parseKKTV(body []byte) Outcome {
	var value struct {
		Status struct {
			Type string `json:"type"`
		} `json:"status"`
		Data struct {
			Country   string `json:"country"`
			IsAllowed *bool  `json:"is_allowed"`
		} `json:"data"`
	}
	if outcome := decodeJSON(body, &value); outcome.State != "" {
		return outcome
	}
	if !strings.EqualFold(strings.TrimSpace(value.Status.Type), "OK") {
		return Unexpected(fmt.Sprintf("unexpected KKTV status %q", value.Status.Type))
	}
	region := strings.ToLower(strings.TrimSpace(value.Data.Country))
	if region == "" {
		return ParseFailure(fmt.Errorf("KKTV country is missing"))
	}
	if value.Data.IsAllowed == nil {
		return ParseFailure(fmt.Errorf("KKTV allowance flag is missing"))
	}
	if *value.Data.IsAllowed {
		return Outcome{State: StateUnlocked, Region: region}
	}
	return Outcome{State: StateBlocked, Region: region}
}

func checkMyVideo(ctx context.Context, client *Client) Outcome {
	resp, err := client.Get(ctx, "https://www.myvideo.net.tw/login.do", map[string]string{"Accept-Language": "zh-TW,zh;q=0.9"})
	if err != nil {
		return Failure(err)
	}
	return myVideoOutcome(resp.StatusCode, resp.FinalURL)
}

func myVideoOutcome(status int, rawURL string) Outcome {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return ParseFailure(fmt.Errorf("parse MyVideo URL: %w", err))
	}
	host := strings.ToLower(parsed.Hostname())
	if host != "myvideo.net.tw" && !strings.HasSuffix(host, ".myvideo.net.tw") {
		return ParseFailure(fmt.Errorf("unexpected MyVideo host %q", host))
	}
	if strings.Contains(strings.ToLower(parsed.Path), "serviceareablock") {
		return Outcome{State: StateBlocked, Region: "tw"}
	}
	switch {
	case status == http.StatusTooManyRequests:
		return Outcome{State: StateRateLimited, Info: "HTTP 429"}
	case status == http.StatusUnavailableForLegalReasons:
		return Outcome{State: StateBlocked, Region: "tw"}
	case status == http.StatusForbidden:
		return Outcome{State: StateBanned, Info: "HTTP 403"}
	case status >= 200 && status < 400:
		return Outcome{State: StateUnlocked, Region: "tw"}
	default:
		return Unexpected(fmt.Sprintf("unexpected MyVideo response: HTTP %d", status))
	}
}

func checkFridayVideo(ctx context.Context, client *Client) Outcome {
	target := "https://video.friday.tw/api2/streaming/get?streamingId=122581&streamingType=2&contentType=4&contentId=1&clientId="
	resp, err := client.Get(ctx, target, map[string]string{"Accept": "application/json", "Accept-Language": "zh-TW,zh;q=0.9"})
	if err != nil {
		return Failure(err)
	}
	if outcome, ok := statusOutcome(resp.StatusCode); ok {
		return outcome
	}
	if resp.StatusCode == http.StatusForbidden {
		return Outcome{State: StateBanned, Info: "HTTP 403"}
	}
	return parseFridayVideo(resp.Body)
}

func parseFridayVideo(body []byte) Outcome {
	var value struct {
		Code string `json:"code"`
	}
	if outcome := decodeJSON(body, &value); outcome.State != "" {
		return outcome
	}
	switch value.Code {
	case "0000":
		return Outcome{State: StateUnlocked, Region: "tw"}
	case "1006":
		return Outcome{State: StateBlocked, Region: "tw"}
	case "":
		return ParseFailure(fmt.Errorf("Friday Video response code is missing"))
	default:
		return Unexpected(fmt.Sprintf("unexpected Friday Video response code %q", value.Code))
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
