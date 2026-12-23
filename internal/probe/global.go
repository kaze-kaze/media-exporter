package probe

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

const disneyClientAuthorization = "ZGlzbmV5JmJyb3dzZXImMS4wLjA.Cu56AgSfBTDag5NiRA81oLHkDZfu5L3CKadnefEAY84"

var disneySupportedPattern = regexp.MustCompile(`(?i)"inSupportedLocation"\s*:\s*(true|false)`)

func globalProbes() []Probe {
	return []Probe{
		{ID: "netflix", Name: "Netflix", Groups: []string{"global"}, IPv4: true, IPv6: true, Check: checkNetflix},
		{ID: "disney_plus", Name: "Disney+", Groups: []string{"global"}, IPv4: true, IPv6: true, Check: checkDisneyPlus},
		{ID: "youtube_premium", Name: "YouTube Premium", Groups: []string{"global"}, IPv4: true, IPv6: true, Check: checkYouTubePremium},
		{ID: "prime_video", Name: "Prime Video", Groups: []string{"global"}, IPv4: true, IPv6: true, Check: checkPrimeVideo},
		{ID: "dazn", Name: "DAZN", Groups: []string{"global"}, IPv4: true, IPv6: false, Check: checkDAZN},
		{ID: "paramount_plus", Name: "Paramount+", Groups: []string{"global"}, IPv4: true, IPv6: true, Check: checkParamountPlus},
	}
}

func checkDAZN(ctx context.Context, client *Client) Outcome {
	payload := "{\"LandingPageKey\":\"generic\",\"Languages\":\"en\",\"Platform\":\"web\",\"PlatformAttributes\":{},\"Manufacturer\":\"\",\"PromoCode\":\"\",\"Version\":\"2\"}"
	resp, err := client.PostJSON(ctx, "https://startup.core.indazn.com/misl/v5/Startup", payload, nil)
	if err != nil {
		return Failure(err)
	}
	if outcome, ok := statusOutcome(resp.StatusCode); ok {
		return outcome
	}
	if resp.StatusCode == http.StatusForbidden || bodyContains(resp.Body, "security policy has been breached", "forbidden") {
		return Outcome{State: StateBanned, Info: "request rejected"}
	}
	return parseDAZN(resp.Body)
}

func parseDAZN(body []byte) Outcome {
	var value struct {
		Region struct {
			Allowed *bool  `json:"isAllowed"`
			Country string `json:"GeolocatedCountry"`
		} `json:"Region"`
	}
	if outcome := decodeJSON(body, &value); outcome.State != "" {
		return outcome
	}
	region := strings.ToLower(strings.TrimSpace(value.Region.Country))
	if value.Region.Allowed == nil {
		return ParseFailure(fmt.Errorf("DAZN allowance flag is missing"))
	}
	if region == "" {
		return ParseFailure(fmt.Errorf("DAZN country is missing"))
	}
	if *value.Region.Allowed {
		return Outcome{State: StateUnlocked, Region: region}
	}
	return Outcome{State: StateBlocked, Region: region}
}

func checkParamountPlus(ctx context.Context, client *Client) Outcome {
	resp, err := client.Get(ctx, "https://www.paramountplus.com/", map[string]string{"Accept-Language": "en-US,en;q=0.9"})
	if err != nil {
		return Failure(err)
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		return Outcome{State: StateRateLimited, Info: "HTTP 429"}
	}
	region, blocked, parseErr := paramountDestination(resp.FinalURL)
	if parseErr != nil {
		return ParseFailure(parseErr)
	}
	if blocked || resp.StatusCode == http.StatusUnavailableForLegalReasons {
		return Outcome{State: StateBlocked, Region: region}
	}
	if resp.StatusCode == http.StatusForbidden {
		return Outcome{State: StateBanned, Region: region, Info: "HTTP 403"}
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 400 {
		return Outcome{State: StateUnlocked, Region: region}
	}
	return Unexpected(fmt.Sprintf("unexpected Paramount+ response: HTTP %d", resp.StatusCode))
}

func paramountDestination(rawURL string) (string, bool, error) {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return "", false, fmt.Errorf("parse Paramount+ URL: %w", err)
	}
	host := strings.ToLower(parsed.Hostname())
	if host != "paramountplus.com" && !strings.HasSuffix(host, ".paramountplus.com") {
		return "", false, fmt.Errorf("unexpected Paramount+ host %q", host)
	}
	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		return "us", false, nil
	}
	first := strings.ToLower(parts[0])
	if first == "intl" || strings.Contains(first, "unavailable") {
		return "", true, nil
	}
	if len(first) == 2 {
		return first, false, nil
	}
	return "", false, fmt.Errorf("Paramount+ region is missing from path %q", parsed.Path)
}

func checkNetflix(ctx context.Context, client *Client) Outcome {
	urls := []string{
		"https://www.netflix.com/title/70143836",
		"https://www.netflix.com/title/81280792",
	}
	responses := make([]Response, 0, len(urls))
	for _, target := range urls {
		resp, err := client.Get(ctx, target, map[string]string{"Accept-Language": "en-US,en;q=0.9"})
		if err != nil {
			return Failure(err)
		}
		responses = append(responses, resp)
	}

	if responses[0].StatusCode == http.StatusTooManyRequests || responses[1].StatusCode == http.StatusTooManyRequests {
		return Outcome{State: StateRateLimited, Info: "HTTP 429"}
	}
	if responses[0].StatusCode == http.StatusForbidden && responses[1].StatusCode == http.StatusForbidden {
		return Outcome{State: StateBanned, Info: "HTTP 403"}
	}
	if responses[0].StatusCode == http.StatusNotFound && responses[1].StatusCode == http.StatusNotFound {
		return Outcome{State: StateRestricted, Info: "originals only"}
	}

	region := ""
	playable := false
	blockedPages := 0
	for _, resp := range responses {
		if region == "" {
			region = extractCountry(resp.Body)
		}
		if bodyContains(resp.Body, "property=\"og:video\"", "data-uia=\"episodes\"", "playableVideo") {
			playable = true
		}
		if resp.StatusCode == http.StatusNotFound || bodyContains(resp.Body, "Oh no!") {
			blockedPages++
		}
	}
	if playable {
		return Outcome{State: StateUnlocked, Region: region}
	}
	if blockedPages == len(responses) {
		return Outcome{State: StateRestricted, Region: region, Info: "originals only"}
	}
	return Unexpected(fmt.Sprintf("unexpected Netflix response: %d,%d", responses[0].StatusCode, responses[1].StatusCode))
}

func checkDisneyPlus(ctx context.Context, client *Client) Outcome {
	devicePayload := "{\"deviceFamily\":\"browser\",\"applicationRuntime\":\"chrome\",\"deviceProfile\":\"windows\",\"attributes\":{}}"
	deviceResp, err := client.PostJSON(ctx, "https://disney.api.edge.bamgrid.com/devices", devicePayload, map[string]string{
		"Authorization": "Bearer " + disneyClientAuthorization,
	})
	if err != nil {
		return Failure(err)
	}
	if outcome, ok := statusOutcome(deviceResp.StatusCode); ok {
		return outcome
	}
	if deviceResp.StatusCode == http.StatusForbidden || bodyContains(deviceResp.Body, "403 ERROR") {
		return Outcome{State: StateBanned, Info: "device authorization rejected"}
	}
	var device struct {
		Assertion string `json:"assertion"`
	}
	if outcome := decodeJSON(deviceResp.Body, &device); outcome.State != "" {
		return outcome
	}
	if device.Assertion == "" {
		return ParseFailure(fmt.Errorf("disney assertion is missing"))
	}

	tokenResp, err := client.PostForm(ctx, "https://disney.api.edge.bamgrid.com/token", url.Values{
		"grant_type":         {"urn:ietf:params:oauth:grant-type:token-exchange"},
		"latitude":           {"0"},
		"longitude":          {"0"},
		"platform":           {"browser"},
		"subject_token":      {device.Assertion},
		"subject_token_type": {"urn:bamtech:params:oauth:token-type:device"},
	}, map[string]string{"Authorization": disneyClientAuthorization})
	if err != nil {
		return Failure(err)
	}
	if outcome, ok := statusOutcome(tokenResp.StatusCode); ok {
		return outcome
	}
	if tokenResp.StatusCode == http.StatusForbidden || bodyContains(tokenResp.Body, "forbidden-location", "403 ERROR") {
		return Outcome{State: StateBlocked, Info: "forbidden location"}
	}
	var token struct {
		RefreshToken string `json:"refresh_token"`
	}
	if outcome := decodeJSON(tokenResp.Body, &token); outcome.State != "" {
		return outcome
	}
	if token.RefreshToken == "" {
		return ParseFailure(fmt.Errorf("disney refresh token is missing"))
	}

	pageResp, err := client.Get(ctx, "https://www.disneyplus.com", nil)
	if err != nil {
		return Failure(err)
	}
	if strings.Contains(pageResp.FinalURL, "preview") || strings.Contains(pageResp.FinalURL, "unavailable") {
		return Outcome{State: StateBlocked, Info: "unavailable landing page"}
	}

	query := fmt.Sprintf("{\"query\":\"mutation refreshToken($input: RefreshTokenInput!) { refreshToken(refreshToken: $input) { activeSession { sessionId } } }\",\"variables\":{\"input\":{\"refreshToken\":%q}}}", token.RefreshToken)
	geoResp, err := client.PostJSON(ctx, "https://disney.api.edge.bamgrid.com/graph/v1/device/graphql", query, map[string]string{
		"Authorization": disneyClientAuthorization,
	})
	if err != nil {
		return Failure(err)
	}
	if outcome, ok := statusOutcome(geoResp.StatusCode); ok {
		return outcome
	}
	match := disneySupportedPattern.FindSubmatch(geoResp.Body)
	if len(match) < 2 {
		return ParseFailure(fmt.Errorf("disney support flag is missing"))
	}
	region := extractCountry(geoResp.Body)
	if !strings.EqualFold(string(match[1]), "true") {
		return Outcome{State: StateBlocked, Region: region}
	}
	if region == "" {
		return ParseFailure(fmt.Errorf("disney country code is missing"))
	}
	return Outcome{State: StateUnlocked, Region: region}
}

func checkYouTubePremium(ctx context.Context, client *Client) Outcome {
	resp, err := client.Get(ctx, "https://www.youtube.com/premium", map[string]string{
		"Accept-Language": "en-US,en;q=0.9",
		"Cookie":          "CONSENT=YES+cb.20220301-11-p0.en+FX+700",
	})
	if err != nil {
		return Failure(err)
	}
	if outcome, ok := statusOutcome(resp.StatusCode); ok {
		return outcome
	}
	if resp.StatusCode == http.StatusForbidden {
		return Outcome{State: StateBanned, Info: "HTTP 403"}
	}
	if bodyContains(resp.Body, "www.google.cn") {
		return Outcome{State: StateBlocked, Region: "cn"}
	}
	if bodyContains(resp.Body, "Premium is not available in your country") {
		return Outcome{State: StateBlocked}
	}
	region := extractCountry(resp.Body)
	if region != "" || bodyContains(resp.Body, "premiumPurchaseButton", "manageSubscriptionButton", "Start trial", "ad-free", "/month") {
		return Outcome{State: StateUnlocked, Region: region}
	}
	return Unexpected(fmt.Sprintf("unexpected YouTube response: HTTP %d", resp.StatusCode))
}

func checkPrimeVideo(ctx context.Context, client *Client) Outcome {
	resp, err := client.Get(ctx, "https://www.primevideo.com", map[string]string{"Accept-Language": "en-US,en;q=0.9"})
	if err != nil {
		return Failure(err)
	}
	if outcome, ok := statusOutcome(resp.StatusCode); ok {
		return outcome
	}
	if resp.StatusCode == http.StatusForbidden {
		return Outcome{State: StateBanned, Info: "HTTP 403"}
	}
	if bodyContains(resp.Body, "api-services-support@amazon.com") {
		return Outcome{State: StateBlocked}
	}
	region := extractPrimeTerritory(resp.Body)
	if region == "" {
		return ParseFailure(fmt.Errorf("prime video territory is missing: HTTP %d", resp.StatusCode))
	}
	for _, blocked := range []string{"cn", "cu", "ir", "kp", "sy"} {
		if region == blocked {
			return Outcome{State: StateBlocked, Region: region}
		}
	}
	return Outcome{State: StateUnlocked, Region: region}
}
