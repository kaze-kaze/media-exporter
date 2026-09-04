package probe

import (
	"context"
	"fmt"
	"net/http"
	"strings"
)

func aiProbes() []Probe {
	return []Probe{
		{ID: "chatgpt", Name: "ChatGPT", Groups: []string{"ai"}, IPv4: true, IPv6: false, Check: checkChatGPT},
		{ID: "gemini", Name: "Gemini", Groups: []string{"ai"}, IPv4: true, IPv6: true, Check: checkGemini},
		{ID: "claude", Name: "Claude", Groups: []string{"ai"}, IPv4: true, IPv6: true, Check: checkClaude},
	}
}

func checkChatGPT(ctx context.Context, client *Client) Outcome {
	resp, err := client.Get(ctx, "https://api.openai.com/compliance/cookie_requirements", map[string]string{
		"Accept":        "application/json",
		"Authorization": "Bearer null",
		"Origin":        "https://platform.openai.com",
		"Referer":       "https://platform.openai.com/",
	})
	if err != nil {
		return Failure(err)
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		return Outcome{State: StateRateLimited, Region: optionalTraceRegion(ctx, client, "https://chatgpt.com/cdn-cgi/trace"), Info: "HTTP 429"}
	}
	if isChallengePage(resp.Body) {
		return Outcome{State: StateBanned, Info: "WAF"}
	}
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusUnavailableForLegalReasons {
		return Outcome{State: StateBlocked, Region: optionalTraceRegion(ctx, client, "https://chatgpt.com/cdn-cgi/trace")}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return Unexpected(fmt.Sprintf("unexpected ChatGPT response: HTTP %d", resp.StatusCode))
	}
	var value struct {
		UnsupportedCountry    *bool `json:"unsupported_country"`
		CookieConsentRequired *bool `json:"cookie_consent_required"`
	}
	if outcome := decodeJSON(resp.Body, &value); outcome.State != "" {
		return outcome
	}
	if value.UnsupportedCountry == nil && value.CookieConsentRequired == nil {
		return ParseFailure(fmt.Errorf("ChatGPT compliance fields are missing"))
	}
	region := optionalTraceRegion(ctx, client, "https://chatgpt.com/cdn-cgi/trace")
	if boolIsTrue(value.UnsupportedCountry) || aiRegionRestricted(region) {
		return Outcome{State: StateBlocked, Region: region}
	}
	if region == "t1" {
		region = "tor"
	}
	return Outcome{State: StateUnlocked, Region: region}
}

func checkGemini(ctx context.Context, client *Client) Outcome {
	resp, err := client.Get(ctx, "https://gemini.google.com/", map[string]string{"Accept-Language": "en-US,en;q=0.9"})
	if err != nil {
		return Failure(err)
	}
	region := optionalTraceRegion(ctx, client, "https://www.cloudflare.com/cdn-cgi/trace")
	if resp.StatusCode == http.StatusTooManyRequests {
		return Outcome{State: StateRateLimited, Region: region, Info: "HTTP 429"}
	}
	if resp.StatusCode == http.StatusUnavailableForLegalReasons || bodyContains(resp.Body, "isn't currently supported in your country", "not available in your country") {
		return Outcome{State: StateBlocked, Region: region}
	}
	if resp.StatusCode == http.StatusForbidden {
		return Outcome{State: StateBanned, Region: region, Info: "HTTP 403"}
	}
	if resp.StatusCode == http.StatusOK && bodyContains(resp.Body, "45631641,null,true", "45617354,null,true") {
		return Outcome{State: StateUnlocked, Region: region}
	}
	return Unexpected(fmt.Sprintf("unexpected Gemini response: HTTP %d", resp.StatusCode))
}

func checkClaude(ctx context.Context, client *Client) Outcome {
	resp, err := client.Get(ctx, "https://claude.ai/", map[string]string{"Accept-Language": "en-US,en;q=0.9"})
	if err != nil {
		return Failure(err)
	}
	region := optionalTraceRegion(ctx, client, "https://claude.ai/cdn-cgi/trace")
	if resp.StatusCode == http.StatusTooManyRequests {
		return Outcome{State: StateRateLimited, Region: region, Info: "HTTP 429"}
	}
	if isChallengePage(resp.Body) {
		return Outcome{State: StateBanned, Region: region, Info: "WAF"}
	}
	if resp.StatusCode == http.StatusUnavailableForLegalReasons || aiRegionRestricted(region) {
		return Outcome{State: StateBlocked, Region: region}
	}
	if resp.StatusCode == http.StatusForbidden {
		return Outcome{State: StateBanned, Region: region, Info: "HTTP 403"}
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 400 {
		return Outcome{State: StateUnlocked, Region: region}
	}
	return Unexpected(fmt.Sprintf("unexpected Claude response: HTTP %d", resp.StatusCode))
}

func optionalTraceRegion(ctx context.Context, client *Client, target string) string {
	resp, err := client.Get(ctx, target, nil)
	if err != nil || resp.StatusCode != http.StatusOK {
		return ""
	}
	return parseTraceRegion(resp.Body)
}

func aiRegionRestricted(region string) bool {
	switch strings.ToLower(region) {
	case "cn", "cu", "ir", "kp", "ru", "sy":
		return true
	default:
		return false
	}
}
