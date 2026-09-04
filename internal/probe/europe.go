package probe

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

func europeProbes() []Probe {
	return []Probe{
		{ID: "bbc_iplayer", Name: "BBC iPlayer", Groups: []string{"europe"}, IPv4: true, IPv6: false, Check: checkBBCiPlayer},
		{ID: "itvx", Name: "ITVX", Groups: []string{"europe"}, IPv4: true, IPv6: false, Check: checkITVX},
		{ID: "zdf", Name: "ZDF", Groups: []string{"europe"}, IPv4: true, IPv6: false, Check: checkZDF},
		{ID: "channel_4", Name: "Channel 4", Groups: []string{"europe"}, IPv4: true, IPv6: false, Check: checkChannel4},
		{ID: "france_tv", Name: "France.tv", Groups: []string{"europe"}, IPv4: true, IPv6: true, Check: checkFranceTV},
		{ID: "canal_plus", Name: "Canal+", Groups: []string{"europe"}, IPv4: true, IPv6: false, Check: checkCanalPlus},
	}
}

func checkChannel4(ctx context.Context, client *Client) Outcome {
	resp, err := client.Get(ctx, "https://www.channel4.com/simulcast/channels/C4", map[string]string{"Accept-Language": "en-GB,en;q=0.9"})
	if err != nil {
		return Failure(err)
	}
	return channel4Outcome(resp.StatusCode, resp.Body)
}

func channel4Outcome(status int, body []byte) Outcome {
	if status != http.StatusTooManyRequests && isChallengePage(body) {
		return Outcome{State: StateBanned, Info: "WAF"}
	}
	switch status {
	case http.StatusForbidden, http.StatusUnavailableForLegalReasons:
		return Outcome{State: StateBlocked, Region: "gb"}
	case http.StatusTooManyRequests:
		return Outcome{State: StateRateLimited, Info: "HTTP 429"}
	default:
		return Unexpected(fmt.Sprintf("unexpected Channel 4 response: HTTP %d", status))
	}
}

func checkFranceTV(ctx context.Context, client *Client) Outcome {
	resp, err := client.Get(ctx, "https://geo-info.ftven.fr/ws/edgescape.json", map[string]string{"Accept": "application/json"})
	if err != nil {
		return Failure(err)
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		return Outcome{State: StateRateLimited, Info: "HTTP 429"}
	}
	if resp.StatusCode == http.StatusUnavailableForLegalReasons {
		return Outcome{State: StateBlocked, Region: "fr"}
	}
	if resp.StatusCode == http.StatusForbidden {
		return Outcome{State: StateBanned, Info: "HTTP 403"}
	}
	return parseFranceTV(resp.Body)
}

func parseFranceTV(body []byte) Outcome {
	var value struct {
		Response struct {
			GeoInfo struct {
				CountryCode string `json:"country_code"`
			} `json:"geo_info"`
		} `json:"reponse"`
	}
	if outcome := decodeJSON(body, &value); outcome.State != "" {
		return outcome
	}
	region := strings.ToLower(strings.TrimSpace(value.Response.GeoInfo.CountryCode))
	if region == "" {
		return ParseFailure(fmt.Errorf("France.tv country is missing"))
	}
	if region == "fr" {
		return Outcome{State: StateUnlocked, Region: region}
	}
	return Outcome{State: StateBlocked, Region: region}
}

func checkCanalPlus(ctx context.Context, client *Client) Outcome {
	resp, err := client.Get(ctx, "https://boutique-tunnel.canalplus.com/", map[string]string{"Accept-Language": "fr-FR,fr;q=0.9"})
	if err != nil {
		return Failure(err)
	}
	return canalPlusOutcome(resp.StatusCode, resp.FinalURL)
}

func canalPlusOutcome(status int, rawURL string) Outcome {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return ParseFailure(fmt.Errorf("parse Canal+ URL: %w", err))
	}
	host := strings.ToLower(parsed.Hostname())
	if host != "canalplus.com" && !strings.HasSuffix(host, ".canalplus.com") {
		return ParseFailure(fmt.Errorf("unexpected Canal+ host %q", host))
	}
	path := strings.ToLower(parsed.Path)
	if strings.Contains(path, "othercountry") || strings.Contains(path, "other-country-blocking") {
		return Outcome{State: StateBlocked, Region: "fr"}
	}
	switch {
	case status == http.StatusTooManyRequests:
		return Outcome{State: StateRateLimited, Info: "HTTP 429"}
	case status == http.StatusUnavailableForLegalReasons:
		return Outcome{State: StateBlocked, Region: "fr"}
	case status == http.StatusForbidden:
		return Outcome{State: StateBanned, Info: "HTTP 403"}
	case status >= 200 && status < 400:
		return Outcome{State: StateUnlocked, Region: "fr"}
	default:
		return Unexpected(fmt.Sprintf("unexpected Canal+ response: HTTP %d", status))
	}
}

func checkBBCiPlayer(ctx context.Context, client *Client) Outcome {
	target := "https://open.live.bbc.co.uk/mediaselector/6/select/version/2.0/mediaset/pc/vpid/bbc_one_london/format/json/jsfunc/JS_callbacks0"
	resp, err := client.Get(ctx, target, map[string]string{"Accept-Language": "en-GB,en;q=0.9"})
	if err != nil {
		return Failure(err)
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		return Outcome{State: StateRateLimited, Info: "HTTP 429"}
	}
	if resp.StatusCode == http.StatusUnavailableForLegalReasons || bodyContains(resp.Body, "geolocation") {
		return Outcome{State: StateBlocked, Region: "gb"}
	}
	if resp.StatusCode == http.StatusOK {
		return Outcome{State: StateUnlocked, Region: "gb"}
	}
	return Unexpected(fmt.Sprintf("unexpected BBC response: HTTP %d", resp.StatusCode))
}

func checkITVX(ctx context.Context, client *Client) Outcome {
	resp, err := client.Get(ctx, "https://simulcast.itv.com/playlist/itvonline/ITV", map[string]string{
		"Accept-Language": "en-GB,en;q=0.9",
		"Referer":         "https://www.itv.com/",
	})
	if err != nil {
		return Failure(err)
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		return Outcome{State: StateRateLimited, Info: "HTTP 429"}
	}
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusUnavailableForLegalReasons || bodyContains(resp.Body, "Outside Of Allowed Geographic Region") {
		return Outcome{State: StateBlocked, Region: "gb"}
	}
	if resp.StatusCode == http.StatusOK && strings.HasPrefix(strings.TrimSpace(string(resp.Body)), "#EXTM3U") {
		return Outcome{State: StateUnlocked, Region: "gb"}
	}
	return Unexpected(fmt.Sprintf("unexpected ITVX response: HTTP %d", resp.StatusCode))
}

func checkZDF(ctx context.Context, client *Client) Outcome {
	resp, err := client.Get(ctx, "https://ssl.zdf.de/geo/de/geo.txt", map[string]string{
		"User-Agent": "Mozilla/5.0 (Linux; Android 13) AppleWebKit/537.36 Chrome/124 Mobile Safari/537.36",
	})
	if err != nil {
		return Failure(err)
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		return Outcome{State: StateRateLimited, Info: "HTTP 429"}
	}
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusUnavailableForLegalReasons {
		return Outcome{State: StateBlocked, Region: "de"}
	}
	if resp.StatusCode == http.StatusOK && !isChallengePage(resp.Body) {
		return Outcome{State: StateUnlocked, Region: "de"}
	}
	return Unexpected(fmt.Sprintf("unexpected ZDF response: HTTP %d", resp.StatusCode))
}
