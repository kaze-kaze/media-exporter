package probe

import (
	"context"
	"fmt"
	"net/http"
)

func europeProbes() []Probe {
	return []Probe{
		{ID: "bbc_iplayer", Name: "BBC iPlayer", Groups: []string{"europe"}, IPv4: true, IPv6: false, Check: checkBBCiPlayer},
		{ID: "itvx", Name: "ITVX", Groups: []string{"europe"}, IPv4: true, IPv6: false, Check: checkITVX},
		{ID: "zdf", Name: "ZDF", Groups: []string{"europe"}, IPv4: true, IPv6: false, Check: checkZDF},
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
	if resp.StatusCode == http.StatusNotFound || bodyContains(resp.Body, "Playlist", "#EXTM3U") {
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
	if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusNotFound {
		return Outcome{State: StateUnlocked, Region: "de"}
	}
	return Unexpected(fmt.Sprintf("unexpected ZDF response: HTTP %d", resp.StatusCode))
}
