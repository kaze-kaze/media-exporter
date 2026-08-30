package probe

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

func southeastAsiaProbes() []Probe {
	return []Probe{
		{ID: "mewatch", Name: "meWATCH", Groups: []string{"southeast-asia"}, IPv4: true, IPv6: false, Check: checkMeWatch},
		{ID: "viu", Name: "Viu", Groups: []string{"southeast-asia"}, IPv4: true, IPv6: false, Check: checkViu},
	}
}

func checkMeWatch(ctx context.Context, client *Client) Outcome {
	target := "https://cdn.mewatch.sg/api/items/97098/videos?delivery=stream%2Cprogressive&ff=idp%2Cldp%2Crpt%2Ccd&lang=en&resolution=External&segments=all"
	resp, err := client.Get(ctx, target, map[string]string{"Accept-Language": "en-SG,en;q=0.9"})
	if err != nil {
		return Failure(err)
	}
	if outcome, ok := statusOutcome(resp.StatusCode); ok {
		return outcome
	}
	var value struct {
		Code int `json:"code"`
	}
	if errOutcome := decodeJSON(resp.Body, &value); errOutcome.State != "" && resp.StatusCode == http.StatusOK {
		return errOutcome
	}
	if value.Code == 8002 || bodyContains(resp.Body, "location that is not permitted by the license") {
		return Outcome{State: StateBlocked, Region: "sg"}
	}
	if resp.StatusCode == http.StatusOK && bodyContains(resp.Body, "deliveryType", "url") {
		return Outcome{State: StateUnlocked, Region: "sg"}
	}
	if resp.StatusCode == http.StatusForbidden {
		return Outcome{State: StateBlocked, Region: "sg"}
	}
	return Unexpected(fmt.Sprintf("unexpected meWATCH response: HTTP %d", resp.StatusCode))
}

func checkViu(ctx context.Context, client *Client) Outcome {
	resp, err := client.Get(ctx, "https://www.viu.com/", map[string]string{"Accept-Language": "en-SG,en;q=0.9"})
	if err != nil {
		return Failure(err)
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		return Outcome{State: StateRateLimited, Info: "HTTP 429"}
	}
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusUnavailableForLegalReasons || strings.Contains(strings.ToLower(resp.FinalURL), "no-service") {
		return Outcome{State: StateBlocked}
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 400 {
		return Outcome{State: StateUnlocked, Region: viuRegion(resp.FinalURL)}
	}
	return Unexpected(fmt.Sprintf("unexpected Viu response: HTTP %d", resp.StatusCode))
}

func viuRegion(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	known := map[string]bool{
		"hk": true, "sg": true, "my": true, "ph": true, "th": true, "id": true,
		"mm": true, "za": true, "ae": true, "sa": true, "qa": true, "kw": true,
	}
	for _, part := range strings.Split(strings.ToLower(parsed.Path), "/") {
		if known[part] {
			return part
		}
	}
	return ""
}
