package probe

import (
	"context"
	"net/http"
	"strings"
)

func japanProbes() []Probe {
	return []Probe{
		{ID: "abema", Name: "Abema", Groups: []string{"japan"}, IPv4: true, IPv6: false, Check: checkAbema},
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
	if strings.EqualFold(value.ISOCountryCode, "JP") {
		return Outcome{State: StateUnlocked, Region: "jp"}
	}
	if value.Message == "blocked_location" || value.Message == "anonymous_ip" {
		return Outcome{State: StateBlocked, Region: strings.ToLower(value.ISOCountryCode)}
	}
	return Outcome{State: StateRestricted, Region: strings.ToLower(value.ISOCountryCode), Info: "overseas catalog only"}
}
