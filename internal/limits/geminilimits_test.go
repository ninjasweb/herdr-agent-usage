package limits

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ninjasweb/herdr-agent-usage/internal/providers/gemini"
)

func TestCollectGeminiLimits_MissingCredentials(t *testing.T) {
	t.Setenv("USAGEBAR_GEMINI_CACHE_PATH", filepath.Join(t.TempDir(), "gemini-quota.json"))
	pl := CollectGeminiLimits(1_700_000_000_000, CollectGeminiLimitsOptions{
		CredentialsPath: filepath.Join(t.TempDir(), "missing.json"),
	})
	if pl.ProviderID != "gemini" {
		t.Fatalf("ProviderID = %q, want gemini", pl.ProviderID)
	}
	if pl.Primary != nil || pl.Secondary != nil {
		t.Fatalf("expected nil windows when credentials missing")
	}
	if pl.Note == nil || !strings.Contains(*pl.Note, "oauth_creds.json") {
		t.Fatalf("unexpected note: %v", pl.Note)
	}
}

func TestCollectGeminiLimits_ParsesProAndFlashBuckets(t *testing.T) {
	dir := t.TempDir()
	credsPath := filepath.Join(dir, "oauth_creds.json")
	if err := os.WriteFile(credsPath, []byte(`{"access_token":"tok","refresh_token":"ref","expiry_date":9999999999999}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "google_accounts.json"), []byte(`{"active":"user@example.com"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("USAGEBAR_GEMINI_CACHE_PATH", filepath.Join(dir, "gemini-quota.json"))

	proRem := 0.72
	flashRem := 0.90
	pl := CollectGeminiLimits(1_700_000_000_000, CollectGeminiLimitsOptions{
		CredentialsPath: credsPath,
		FetchStatus: func(creds *gemini.Credentials, _ int64) (*GeminiQuotaStatus, error) {
			if creds.ActiveEmail != "user@example.com" {
				t.Errorf("ActiveEmail = %q, want user@example.com", creds.ActiveEmail)
			}
			return &GeminiQuotaStatus{
				PlanName: "Gemini Code Assist",
				Buckets: []GeminiQuotaBucket{
					{ModelID: "gemini-2.5-pro", RemainingFraction: &proRem, ResetTime: "2026-11-27T00:00:00Z"},
					{ModelID: "gemini-2.5-flash", RemainingFraction: &flashRem, ResetTime: "2026-11-27T00:00:00Z"},
				},
			}, nil
		},
	})
	if pl.Primary == nil || int(pl.Primary.UsedPercentage+0.5) != 28 {
		t.Fatalf("Primary = %+v, want ~28%% used", pl.Primary)
	}
	if pl.Secondary == nil || int(pl.Secondary.UsedPercentage+0.5) != 10 {
		t.Fatalf("Secondary = %+v, want ~10%% used", pl.Secondary)
	}
	if pl.PlanType == nil || *pl.PlanType != "Gemini Code Assist" {
		t.Fatalf("PlanType = %v, want Gemini Code Assist", pl.PlanType)
	}
	if pl.Note == nil || !strings.Contains(*pl.Note, "user@example.com") {
		t.Fatalf("Note = %v, want account email", pl.Note)
	}
}

func TestCollectGeminiLimits_IneligibleReason(t *testing.T) {
	dir := t.TempDir()
	credsPath := filepath.Join(dir, "oauth_creds.json")
	if err := os.WriteFile(credsPath, []byte(`{"access_token":"tok","refresh_token":"ref"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("USAGEBAR_GEMINI_CACHE_PATH", filepath.Join(dir, "gemini-quota.json"))

	pl := CollectGeminiLimits(1_700_000_000_000, CollectGeminiLimitsOptions{
		CredentialsPath: credsPath,
		FetchStatus: func(_ *gemini.Credentials, _ int64) (*GeminiQuotaStatus, error) {
			return &GeminiQuotaStatus{
				IneligibleReason: "This client is no longer supported for Gemini Code Assist for individuals.",
			}, nil
		},
	})
	if pl.Primary != nil || pl.Secondary != nil {
		t.Fatalf("expected nil windows for ineligible account")
	}
	if pl.Note == nil || !strings.Contains(*pl.Note, "no longer supported") {
		t.Fatalf("unexpected note: %v", pl.Note)
	}
}
