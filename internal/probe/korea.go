package probe

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strings"
)

var kbsDomesticPattern = regexp.MustCompile(`(?i)\\?"Domestic\\?"\s*:\s*(true|false)`)

func koreaProbes() []Probe {
	return []Probe{
		{ID: "tving", Name: "TVING", Groups: []string{"korea"}, IPv4: true, IPv6: false, Check: checkTving},
		{ID: "coupang_play", Name: "Coupang Play", Groups: []string{"korea"}, IPv4: true, IPv6: false, Check: checkCoupangPlay},
		{ID: "kbs_domestic", Name: "KBS Domestic", Groups: []string{"korea"}, IPv4: true, IPv6: false, Check: checkKBSDomestic},
	}
}

func checkKBSDomestic(ctx context.Context, client *Client) Outcome {
	target := "https://vod.kbs.co.kr/index.html?source=episode&sname=vod&stype=vod&program_code=T2022-0690&program_id=PS-2022164275-01-000&broadcast_complete_yn=N&local_station_code=00&section_code=03"
	resp, err := client.Get(ctx, target, map[string]string{"Accept-Language": "ko-KR,ko;q=0.9"})
	if err != nil {
		return Failure(err)
	}
	if outcome, ok := statusOutcome(resp.StatusCode); ok {
		return outcome
	}
	if resp.StatusCode == http.StatusForbidden {
		return Outcome{State: StateBanned, Info: "HTTP 403"}
	}
	return parseKBSDomestic(resp.Body)
}

func parseKBSDomestic(body []byte) Outcome {
	match := kbsDomesticPattern.FindSubmatch(body)
	if len(match) < 2 {
		return ParseFailure(fmt.Errorf("KBS domestic flag is missing"))
	}
	if strings.EqualFold(string(match[1]), "true") {
		return Outcome{State: StateUnlocked, Region: "kr"}
	}
	return Outcome{State: StateBlocked, Region: "kr"}
}

func checkTving(ctx context.Context, client *Client) Outcome {
	target := "https://api.tving.com/v2a/media/stream/info?apiKey=1e7952d0917d6aab1f0293a063697610&mediaCode=RV60891248"
	resp, err := client.Get(ctx, target, map[string]string{"Accept-Language": "ko-KR,ko;q=0.9"})
	if err != nil {
		return Failure(err)
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		return Outcome{State: StateRateLimited, Info: "HTTP 429"}
	}
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusUnavailableForLegalReasons || bodyContains(resp.Body, "only available in South Korea", "global audience soon") {
		return Outcome{State: StateBlocked, Region: "kr"}
	}
	if bodyContains(resp.Body, "vod_type") {
		return Outcome{State: StateUnlocked, Region: "kr"}
	}
	if resp.StatusCode == http.StatusOK {
		return Outcome{State: StateBlocked, Region: "kr"}
	}
	return Unexpected(fmt.Sprintf("unexpected TVING response: HTTP %d", resp.StatusCode))
}

func checkCoupangPlay(ctx context.Context, client *Client) Outcome {
	resp, err := client.Get(ctx, "https://www.coupangplay.com/", map[string]string{"Accept-Language": "ko-KR,ko;q=0.9"})
	if err != nil {
		return Failure(err)
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		return Outcome{State: StateRateLimited, Info: "HTTP 429"}
	}
	if resp.StatusCode == http.StatusForbidden {
		return Outcome{State: StateBanned, Region: "kr", Info: "HTTP 403"}
	}
	if resp.StatusCode == http.StatusUnavailableForLegalReasons || strings.Contains(resp.FinalURL, "not-available") || bodyContains(resp.Body, "is not available in your region") {
		return Outcome{State: StateBlocked, Region: "kr"}
	}
	if resp.StatusCode == http.StatusOK {
		return Outcome{State: StateUnlocked, Region: "kr"}
	}
	return Unexpected(fmt.Sprintf("unexpected Coupang Play response: HTTP %d", resp.StatusCode))
}
