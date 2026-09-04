package probe

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

var (
	twoLetterCountryPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)"countryCode"\s*:\s*"([A-Z]{2})"`),
		regexp.MustCompile(`(?i)"contentRegion"\s*:\s*"([A-Z]{2})"`),
		regexp.MustCompile(`(?i)"requestCountry"\s*:\s*\{\s*"id"\s*:\s*"([A-Z]{2})"`),
		regexp.MustCompile(`(?i)"preferredLocale"\s*:\s*\{[^}]*"country"\s*:\s*"([A-Z]{2})"`),
		regexp.MustCompile(`(?i)data-country\s*=\s*"([A-Z]{2})"`),
	}
	primeTerritoryPattern = regexp.MustCompile(`(?i)"currentTerritory"\s*:\s*"([A-Z]{2})"`)
)

func bodyContains(body []byte, values ...string) bool {
	text := strings.ToLower(string(body))
	for _, value := range values {
		if strings.Contains(text, strings.ToLower(value)) {
			return true
		}
	}
	return false
}

func isChallengePage(body []byte) bool {
	return bodyContains(body, "attention required", "cf-chl", "checking your browser", "just a moment", "request blocked", "unusual traffic")
}

func boolIsTrue(value *bool) bool {
	return value != nil && *value
}

func boolIsFalse(value *bool) bool {
	return value != nil && !*value
}

func extractCountry(body []byte) string {
	text := string(body)
	for _, pattern := range twoLetterCountryPatterns {
		match := pattern.FindStringSubmatch(text)
		if len(match) > 1 {
			return strings.ToLower(match[1])
		}
	}
	return ""
}

func extractPrimeTerritory(body []byte) string {
	match := primeTerritoryPattern.FindSubmatch(body)
	if len(match) < 2 {
		return ""
	}
	return strings.ToLower(string(match[1]))
}

func decodeJSON(body []byte, target any) Outcome {
	if err := json.Unmarshal(body, target); err != nil {
		return ParseFailure(fmt.Errorf("invalid JSON response: %w", err))
	}
	return Outcome{}
}

func statusOutcome(status int) (Outcome, bool) {
	switch status {
	case 429:
		return Outcome{State: StateRateLimited, Info: "HTTP 429"}, true
	case 451:
		return Outcome{State: StateBlocked, Info: "HTTP 451"}, true
	}
	return Outcome{}, false
}

func parseTraceRegion(body []byte) string {
	for _, line := range strings.Split(string(body), "\n") {
		if value, ok := strings.CutPrefix(strings.TrimSpace(line), "loc="); ok {
			value = strings.ToLower(strings.TrimSpace(value))
			if len(value) == 2 || value == "t1" {
				return value
			}
		}
	}
	return ""
}
