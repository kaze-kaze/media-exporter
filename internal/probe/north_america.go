package probe

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

func northAmericaProbes() []Probe {
	return []Probe{
		{ID: "hulu", Name: "Hulu", Groups: []string{"north-america"}, IPv4: true, IPv6: false, Check: checkHulu},
		{ID: "peacock", Name: "Peacock", Groups: []string{"north-america"}, IPv4: true, IPv6: true, Check: checkPeacock},
	}
}

func checkHulu(ctx context.Context, client *Client) Outcome {
	page, err := client.Get(ctx, "https://www.hulu.com", map[string]string{
		"Accept-Language": "en-US,en;q=0.9",
		"Cache-Control":   "no-cache",
	})
	if err != nil {
		return Failure(err)
	}
	if page.StatusCode == http.StatusTooManyRequests {
		return Outcome{State: StateRateLimited, Info: "HTTP 429"}
	}
	if page.StatusCode == http.StatusNotAcceptable {
		return Outcome{State: StateBanned, Info: "HTTP 406"}
	}
	if page.StatusCode == http.StatusForbidden || page.StatusCode == http.StatusUnavailableForLegalReasons || bodyContains(page.Body, "GEO_BLOCKED") {
		return Outcome{State: StateBlocked}
	}
	if page.StatusCode != http.StatusOK {
		return Unexpected(fmt.Sprintf("unexpected Hulu page response: HTTP %d", page.StatusCode))
	}

	auth, err := client.PostForm(ctx, "https://auth.hulu.com/v4/web/password/authenticate", url.Values{
		"user_email": {""},
		"password":   {""},
		"scenario":   {"web_password_login"},
	}, map[string]string{
		"Accept":          "application/json",
		"Accept-Language": "en-US,en;q=0.9",
		"Origin":          "https://www.hulu.com",
		"Referer":         "https://www.hulu.com/welcome",
	})
	if err != nil {
		return Failure(err)
	}
	if auth.StatusCode == http.StatusTooManyRequests {
		return Outcome{State: StateRateLimited, Info: "HTTP 429"}
	}
	if auth.StatusCode == http.StatusNotAcceptable {
		return Outcome{State: StateBanned, Info: "HTTP 406"}
	}
	if bodyContains(auth.Body, "GEO_BLOCKED") {
		return Outcome{State: StateBlocked}
	}
	if bodyContains(auth.Body, "LOGIN_FORBIDDEN", "LOGIN_BAD_REQUEST", "Your login is invalid") {
		return Outcome{State: StateUnlocked, Region: "us"}
	}
	return Unexpected(fmt.Sprintf("unexpected Hulu auth response: HTTP %d", auth.StatusCode))
}

func checkPeacock(ctx context.Context, client *Client) Outcome {
	resp, err := client.Get(ctx, "https://www.peacocktv.com/", map[string]string{"Accept-Language": "en-US,en;q=0.9"})
	if err != nil {
		return Failure(err)
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		return Outcome{State: StateRateLimited, Info: "HTTP 429"}
	}
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusUnavailableForLegalReasons || strings.Contains(strings.ToLower(resp.FinalURL), "unavailable") {
		return Outcome{State: StateBlocked}
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 400 {
		return Outcome{State: StateUnlocked, Region: "us"}
	}
	return Unexpected(fmt.Sprintf("unexpected Peacock response: HTTP %d", resp.StatusCode))
}
