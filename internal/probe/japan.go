package probe

import (
	"context"
	"encoding/xml"
	"fmt"
	"net/http"
	"strings"

	"github.com/kaze-kaze/media-exporter/internal/geo"
)

func japanProbes() []Probe {
	return []Probe{
		{ID: "abema", Name: "Abema", Groups: []string{"japan"}, IPv4: true, IPv6: false, Check: checkAbema},
		{ID: "nhk_plus", Name: "NHK+", Groups: []string{"japan"}, IPv4: true, IPv6: false, Check: checkNHKPlus},
		{ID: "tver", Name: "TVer", Groups: []string{"japan"}, IPv4: true, IPv6: true, Check: checkTVer},
		{ID: "dmm_tv", Name: "DMM TV", Groups: []string{"japan"}, IPv4: true, IPv6: true, Check: checkDMMTV},
		{ID: "fod", Name: "FOD", Groups: []string{"japan"}, IPv4: true, IPv6: false, Check: checkFOD},
	}
}

func checkNHKPlus(ctx context.Context, client *Client) Outcome {
	resp, err := client.Get(ctx, "https://location-plus.nhk.jp/geoip/area.json", map[string]string{"Accept": "application/json"})
	if err != nil {
		return Failure(err)
	}
	if outcome, ok := statusOutcome(resp.StatusCode); ok {
		return outcome
	}
	if resp.StatusCode == http.StatusForbidden {
		return Outcome{State: StateBanned, Info: "HTTP 403"}
	}
	return parseNHKPlus(resp.Body)
}

func parseNHKPlus(body []byte) Outcome {
	var value struct {
		CountryCode string `json:"country_code"`
	}
	if outcome := decodeJSON(body, &value); outcome.State != "" {
		return outcome
	}
	region := strings.ToLower(strings.TrimSpace(value.CountryCode))
	if region == "" {
		return ParseFailure(fmt.Errorf("NHK+ country is missing"))
	}
	if region == "jp" {
		return Outcome{State: StateUnlocked, Region: region}
	}
	return Outcome{State: StateBlocked, Region: region}
}

func checkTVer(ctx context.Context, client *Client) Outcome {
	resp, err := client.Get(ctx, "https://playback.api.streaks.jp/v1/projects/tver-simul-ntv/medias/ref:simul-ntv", map[string]string{
		"Accept":            "application/json",
		"Accept-Language":   "ja-JP,ja;q=0.9",
		"X-Streaks-Api-Key": "ntv",
	})
	if err != nil {
		return Failure(err)
	}
	return tverOutcome(resp.StatusCode, resp.Body)
}

func tverOutcome(status int, body []byte) Outcome {
	if status == http.StatusTooManyRequests {
		return Outcome{State: StateRateLimited, Info: "HTTP 429"}
	}
	if status == http.StatusUnavailableForLegalReasons || bodyContains(body, "この動画の視聴は許可されていません", "not available in your region") {
		return Outcome{State: StateBlocked, Region: "jp"}
	}
	if bodyContains(body, "\"status\":403", "\"status\": 403") {
		return Outcome{State: StateBlocked, Region: "jp"}
	}
	if status == http.StatusForbidden {
		return Outcome{State: StateBanned, Info: "HTTP 403"}
	}
	if status == http.StatusOK && bodyContains(body, "\"project_id\"", "\"projectId\"") {
		return Outcome{State: StateUnlocked, Region: "jp"}
	}
	return Unexpected(fmt.Sprintf("unexpected TVer response: HTTP %d", status))
}

func checkDMMTV(ctx context.Context, client *Client) Outcome {
	payload := "{\"player_name\":\"dmmtv_browser\",\"player_version\":\"0.0.0\",\"content_type_detail\":\"VOD_SVOD\",\"content_id\":\"11uvjcm4fw2wdu7drtd1epnvz\",\"purchase_product_id\":null}"
	resp, err := client.PostJSON(ctx, "https://api.beacon.dmm.com/v1/streaming/start", payload, nil)
	if err != nil {
		return Failure(err)
	}
	if outcome, ok := statusOutcome(resp.StatusCode); ok {
		return outcome
	}
	if resp.StatusCode == http.StatusForbidden {
		return Outcome{State: StateBanned, Info: "HTTP 403"}
	}
	return parseDMMTV(resp.Body)
}

func parseDMMTV(body []byte) Outcome {
	var value struct {
		IsBlocked   *bool  `json:"is_blocked"`
		BlockStatus string `json:"block_status"`
	}
	if outcome := decodeJSON(body, &value); outcome.State != "" {
		return outcome
	}
	status := strings.ToUpper(strings.TrimSpace(value.BlockStatus))
	if boolIsTrue(value.IsBlocked) || status == "FOREIGN" {
		return Outcome{State: StateBlocked, Region: "jp"}
	}
	if boolIsFalse(value.IsBlocked) || status == "UNAUTHORIZED" || bodyContains(body, "UNAUTHORIZED") {
		return Outcome{State: StateUnlocked, Region: "jp"}
	}
	return ParseFailure(fmt.Errorf("DMM TV block status is missing"))
}

func checkFOD(ctx context.Context, client *Client) Outcome {
	resp, err := client.Get(ctx, "https://geocontrol1.stream.ne.jp/fod-geo/check.xml?time=1624504256", map[string]string{"Accept": "application/xml,text/xml"})
	if err != nil {
		return Failure(err)
	}
	if outcome, ok := statusOutcome(resp.StatusCode); ok {
		return outcome
	}
	if resp.StatusCode == http.StatusForbidden {
		return Outcome{State: StateBanned, Info: "HTTP 403"}
	}
	return parseFOD(resp.Body)
}

func parseFOD(body []byte) Outcome {
	var value struct {
		Flag struct {
			Type string `xml:"TYPE,attr"`
		} `xml:"FLAG"`
	}
	if err := xml.Unmarshal(body, &value); err != nil {
		return ParseFailure(fmt.Errorf("invalid FOD XML response: %w", err))
	}
	switch strings.ToLower(strings.TrimSpace(value.Flag.Type)) {
	case "true":
		return Outcome{State: StateUnlocked, Region: "jp"}
	case "false":
		return Outcome{State: StateBlocked, Region: "jp"}
	case "":
		return ParseFailure(fmt.Errorf("FOD allowance flag is missing"))
	default:
		return Unexpected(fmt.Sprintf("unexpected FOD allowance flag %q", value.Flag.Type))
	}
}

func checkAbema(ctx context.Context, client *Client) Outcome {
	resp, err := client.Get(ctx, "https://api.abema.io/v1/ip/check?device=android", map[string]string{
		"User-Agent": "Mozilla/5.0 (Linux; Android 13) AppleWebKit/537.36 Chrome/124 Mobile Safari/537.36",
	})
	if err != nil {
		return Failure(err)
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		return Outcome{State: StateRateLimited, Info: "HTTP 429"}
	}
	if resp.StatusCode == http.StatusForbidden {
		return Outcome{State: StateBanned, Info: "HTTP 403"}
	}
	var value struct {
		Message        string `json:"message"`
		ISOCountryCode string `json:"isoCountryCode"`
	}
	if outcome := decodeJSON(resp.Body, &value); outcome.State != "" {
		if bodyContains(resp.Body, "blocked_location", "anonymous_ip") {
			return Outcome{State: StateBlocked}
		}
		return outcome
	}
	country := geo.NormalizeCountry(value.ISOCountryCode)
	if value.Message == "blocked_location" || value.Message == "anonymous_ip" {
		return Outcome{State: StateBlocked, Region: strings.ToLower(country)}
	}
	if country == "" {
		return ParseFailure(fmt.Errorf("Abema country is missing or invalid"))
	}
	if country == "JP" {
		return Outcome{State: StateUnlocked, Region: "jp"}
	}
	return Outcome{State: StateRestricted, Region: strings.ToLower(country), Info: "overseas catalog only"}
}
