/**
 * Gemini CLI limit collection.
 *
 * Gemini CLI persists no local quota ledger: quota lives behind Google's
 * Code Assist API (cloudcode-pa.googleapis.com/v1internal:retrieveUserQuota),
 * authenticated with the OAuth credentials Gemini CLI stores in
 * ~/.gemini/oauth_creds.json. Tokens are refreshed in memory when expired and
 * are never written to usagebar's cache.
 */
package limits

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/ninjasweb/herdr-agent-usage/internal/providers/gemini"
)

const (
	geminiDailyWindowMinutes = 24 * 60
	geminiCodeAssistBaseURL  = "https://cloudcode-pa.googleapis.com/v1internal"
	geminiOAuthTokenURL      = "https://oauth2.googleapis.com/token"
)

// GeminiQuotaBucket is one per-model quota bucket returned by retrieveUserQuota.
type GeminiQuotaBucket struct {
	ModelID           string
	RemainingFraction *float64
	ResetTime         string
}

// GeminiQuotaStatus is the normalized quota snapshot for a Gemini CLI account.
type GeminiQuotaStatus struct {
	PlanName         string
	IneligibleReason string
	Buckets          []GeminiQuotaBucket
}

// CollectGeminiLimitsOptions injects dependencies for testing.
type CollectGeminiLimitsOptions struct {
	CredentialsPath string
	FetchStatus     func(creds *gemini.Credentials, nowMs int64) (*GeminiQuotaStatus, error)
}

type geminiQuotaOutcome int

const (
	geminiQuotaAnswer geminiQuotaOutcome = iota
	geminiQuotaFailed
)

// CollectGeminiLimits builds a ProviderLimits for the signed-in Gemini CLI account.
func CollectGeminiLimits(nowMs int64, opts CollectGeminiLimitsOptions) ProviderLimits {
	const providerID = "gemini"
	const label = "Gemini CLI"

	credsPath := opts.CredentialsPath
	if credsPath == "" {
		credsPath = gemini.ResolveOAuthCredsPath()
	}
	creds := gemini.LoadCredentials(credsPath)
	if creds == nil {
		pl := ProviderLimits{ProviderID: providerID, Label: label, Source: "none", FetchedAtMs: nowMs}
		pl.Note = strPtr("no ~/.gemini/oauth_creds.json — run `gemini` to sign in")
		return pl
	}

	accountID := gemini.CredentialID(creds)
	previous, _ := readGeminiCache()
	if cached, ok := cachedGeminiLimits(previous, accountID, nowMs); ok {
		return cached
	}

	fetchStatus := opts.FetchStatus
	if fetchStatus == nil {
		fetchStatus = fetchGeminiUserQuota
	}

	status, err := fetchStatus(creds, nowMs)
	pl, outcome := geminiProviderLimits(providerID, label, creds.ActiveEmail, status, err, nowMs)

	entry := geminiCacheEntry{
		FetchedAtMs: nowMs,
		AccountID:   accountID,
		Outcome:     geminiOutcomeFetched,
		Limits:      &pl,
	}
	if outcome == geminiQuotaFailed {
		entry.Outcome = geminiOutcomeFailed
		entry.Failure = &pl
		entry.Limits = preservedQuotaSnapshot(previous, accountID)
	}
	saveGeminiCache(entry)
	return pl
}

func geminiProviderLimits(providerID, label, activeEmail string, status *GeminiQuotaStatus, err error, nowMs int64) (ProviderLimits, geminiQuotaOutcome) {
	pl := ProviderLimits{
		ProviderID:  providerID,
		Label:       label,
		Source:      "gemini code-assist api",
		FetchedAtMs: nowMs,
	}
	if err != nil {
		pl.Source = "none"
		pl.Note = strPtr("Gemini quota could not be read: " + err.Error())
		return pl, geminiQuotaFailed
	}

	if status.PlanName != "" {
		plan := status.PlanName
		pl.PlanType = &plan
	}

	proWin, flashWin := pickGeminiWindows(status.Buckets)
	if proWin != nil {
		pl.Primary = proWin
		pl.Secondary = flashWin
	} else if flashWin != nil {
		pl.Primary = flashWin
	}

	if pl.Primary == nil && pl.Secondary == nil {
		pl.Source = "none"
		if status.IneligibleReason != "" {
			pl.Note = strPtr(status.IneligibleReason)
		} else {
			pl.Note = strPtr("Gemini Code Assist returned no quota buckets for this account")
		}
		return pl, geminiQuotaAnswer
	}

	if activeEmail != "" {
		pl.Note = strPtr("account " + activeEmail)
	}
	return pl, geminiQuotaAnswer
}

// pickGeminiWindows selects the tightest Pro-class bucket as Primary and the
// tightest Flash-class bucket as Secondary. If no bucket names Pro or Flash,
// the tightest overall bucket is returned as Primary.
func pickGeminiWindows(buckets []GeminiQuotaBucket) (primary *LimitWindow, secondary *LimitWindow) {
	var bestPro, bestFlash, bestAny *GeminiQuotaBucket
	for i := range buckets {
		b := &buckets[i]
		if b.RemainingFraction == nil || !isFinite(*b.RemainingFraction) {
			continue
		}
		if bestAny == nil || *b.RemainingFraction < *bestAny.RemainingFraction {
			bestAny = b
		}
		lower := strings.ToLower(b.ModelID)
		switch {
		case strings.Contains(lower, "pro"):
			if bestPro == nil || *b.RemainingFraction < *bestPro.RemainingFraction {
				bestPro = b
			}
		case strings.Contains(lower, "flash"):
			if bestFlash == nil || *b.RemainingFraction < *bestFlash.RemainingFraction {
				bestFlash = b
			}
		}
	}
	if bestPro != nil || bestFlash != nil {
		return geminiBucketToWindow(bestPro), geminiBucketToWindow(bestFlash)
	}
	return geminiBucketToWindow(bestAny), nil
}

func geminiBucketToWindow(b *GeminiQuotaBucket) *LimitWindow {
	if b == nil || b.RemainingFraction == nil {
		return nil
	}
	used := (1.0 - *b.RemainingFraction) * 100.0
	if used < 0 {
		used = 0
	}
	if used > 100 {
		used = 100
	}
	mins := geminiDailyWindowMinutes
	w := &LimitWindow{UsedPercentage: used, WindowMinutes: &mins}
	if b.ResetTime != "" {
		if t, err := time.Parse(time.RFC3339, b.ResetTime); err == nil {
			sec := t.Unix()
			w.ResetsAt = &sec
		}
	}
	return w
}

func geminiHTTPClient() *http.Client {
	return &http.Client{
		Timeout: 15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func resolveGeminiAccessToken(creds *gemini.Credentials, nowMs int64) (string, error) {
	if creds.AccessToken != "" && creds.ExpiryDateMs > nowMs+60_000 {
		return creds.AccessToken, nil
	}
	if creds.RefreshToken == "" {
		if creds.AccessToken != "" {
			return creds.AccessToken, nil
		}
		return "", fmt.Errorf("OAuth token expired and no refresh_token available")
	}
	oauthClient := gemini.ResolveOAuthClient()
	if oauthClient == nil {
		if creds.AccessToken != "" {
			return creds.AccessToken, nil
		}
		return "", fmt.Errorf("OAuth token expired; run `gemini` to refresh or set USAGEBAR_GEMINI_OAUTH_CLIENT_ID/SECRET")
	}
	form := url.Values{
		"client_id":     {oauthClient.ClientID},
		"client_secret": {oauthClient.ClientSecret},
		"refresh_token": {creds.RefreshToken},
		"grant_type":    {"refresh_token"},
	}
	req, err := http.NewRequest(http.MethodPost, geminiOAuthTokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := geminiHTTPClient().Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("OAuth token refresh failed (HTTP %d)", resp.StatusCode)
	}
	var parsed struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(payload, &parsed); err != nil || parsed.AccessToken == "" {
		return "", fmt.Errorf("OAuth token refresh returned no access_token")
	}
	return parsed.AccessToken, nil
}

func fetchGeminiUserQuota(creds *gemini.Credentials, nowMs int64) (*GeminiQuotaStatus, error) {
	token, err := resolveGeminiAccessToken(creds, nowMs)
	if err != nil {
		return nil, err
	}

	envProject := strings.TrimSpace(os.Getenv("GOOGLE_CLOUD_PROJECT"))
	if envProject == "" {
		envProject = strings.TrimSpace(os.Getenv("GOOGLE_CLOUD_PROJECT_ID"))
	}

	loadReq := map[string]any{
		"metadata": map[string]any{
			"ideType":    "IDE_UNSPECIFIED",
			"platform":   "PLATFORM_UNSPECIFIED",
			"pluginType": "GEMINI",
		},
	}
	if envProject != "" {
		loadReq["cloudaicompanionProject"] = envProject
		loadReq["metadata"].(map[string]any)["duetProject"] = envProject
	}

	loadBody, err := postGeminiCodeAssist(token, "loadCodeAssist", loadReq)
	if err != nil {
		return nil, err
	}

	var loadResp struct {
		CloudAICompanionProject string `json:"cloudaicompanionProject"`
		CurrentTier             *struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"currentTier"`
		PaidTier *struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"paidTier"`
		IneligibleTiers []struct {
			ReasonCode    string `json:"reasonCode"`
			ReasonMessage string `json:"reasonMessage"`
		} `json:"ineligibleTiers"`
	}
	if err := json.Unmarshal(loadBody, &loadResp); err != nil {
		return nil, fmt.Errorf("malformed loadCodeAssist JSON response")
	}

	status := &GeminiQuotaStatus{}
	if loadResp.PaidTier != nil && loadResp.PaidTier.Name != "" {
		status.PlanName = loadResp.PaidTier.Name
	} else if loadResp.CurrentTier != nil && loadResp.CurrentTier.Name != "" {
		status.PlanName = loadResp.CurrentTier.Name
	}

	projectID := strings.TrimSpace(loadResp.CloudAICompanionProject)
	if projectID == "" {
		projectID = envProject
	}
	if projectID == "" {
		if len(loadResp.IneligibleTiers) > 0 && loadResp.IneligibleTiers[0].ReasonMessage != "" {
			status.IneligibleReason = loadResp.IneligibleTiers[0].ReasonMessage
		} else {
			status.IneligibleReason = "no Code Assist project returned (set GOOGLE_CLOUD_PROJECT or re-login with `gemini`)"
		}
		return status, nil
	}

	quotaBody, err := postGeminiCodeAssist(token, "retrieveUserQuota", map[string]any{
		"project": projectID,
	})
	if err != nil {
		return nil, err
	}
	buckets, err := parseGeminiQuotaResponse(quotaBody)
	if err != nil {
		return nil, err
	}
	status.Buckets = buckets
	return status, nil
}

func postGeminiCodeAssist(token, method string, reqBody map[string]any) ([]byte, error) {
	raw, err := json.Marshal(reqBody)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest(http.MethodPost, geminiCodeAssistBaseURL+":"+method, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := geminiHTTPClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return nil, fmt.Errorf("credential rejected by Google Code Assist (HTTP %d)", resp.StatusCode)
	case resp.StatusCode < 200 || resp.StatusCode >= 300:
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return payload, nil
}

func parseGeminiQuotaResponse(body []byte) ([]GeminiQuotaBucket, error) {
	var parsed struct {
		Buckets []struct {
			ModelID           string   `json:"modelId"`
			RemainingFraction *float64 `json:"remainingFraction"`
			ResetTime         string   `json:"resetTime"`
		} `json:"buckets"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("malformed retrieveUserQuota JSON response")
	}
	out := make([]GeminiQuotaBucket, 0, len(parsed.Buckets))
	for _, b := range parsed.Buckets {
		out = append(out, GeminiQuotaBucket{
			ModelID:           b.ModelID,
			RemainingFraction: b.RemainingFraction,
			ResetTime:         b.ResetTime,
		})
	}
	return out, nil
}
