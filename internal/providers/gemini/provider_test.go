package gemini

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ninjasweb/herdr-agent-usage/internal/provider"
)

func TestProvider_IdentityAndLimitWindowSlot(t *testing.T) {
	if Provider.AgentID() != "gemini" {
		t.Fatalf("AgentID() = %q, want gemini", Provider.AgentID())
	}
	cases := []struct {
		id       string
		wantSlot provider.LimitWindowSlot
		wantMins int
	}{
		{"gemini:daily", provider.LimitWindowPrimary, 1440},
		{"gemini:pro", provider.LimitWindowPrimary, 1440},
		{"gemini:flash", provider.LimitWindowSecondary, 1440},
		{"unknown", provider.LimitWindowNone, 0},
	}
	for _, tc := range cases {
		slot, mins := Provider.LimitWindowSlot(tc.id)
		if slot != tc.wantSlot || mins != tc.wantMins {
			t.Errorf("LimitWindowSlot(%q) = (%v, %d), want (%v, %d)", tc.id, slot, mins, tc.wantSlot, tc.wantMins)
		}
	}
}

func TestLoadCredentialsAndCredentialID(t *testing.T) {
	dir := t.TempDir()
	credsPath := filepath.Join(dir, "oauth_creds.json")
	if err := os.WriteFile(credsPath, []byte(`{"access_token":"tok-abc","refresh_token":"ref-secret-xyz","expiry_date":1800000000000}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "google_accounts.json"), []byte(`{"active":"dev@example.com"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := ResolveOAuthCredsPathIn(dir); got != credsPath {
		t.Fatalf("ResolveOAuthCredsPathIn = %q, want %q", got, credsPath)
	}

	creds := LoadCredentials(credsPath)
	if creds == nil {
		t.Fatal("expected credentials")
	}
	if creds.AccessToken != "tok-abc" || creds.RefreshToken != "ref-secret-xyz" || creds.ActiveEmail != "dev@example.com" {
		t.Fatalf("unexpected creds: %+v", creds)
	}
	id := CredentialID(creds)
	if !strings.HasPrefix(id, "gemini:") {
		t.Fatalf("CredentialID = %q, want gemini: prefix", id)
	}
	if strings.Contains(id, "ref-secret-xyz") || strings.Contains(id, "tok-abc") {
		t.Fatalf("CredentialID leaked raw token: %q", id)
	}
	if CredentialID(creds) != id {
		t.Fatal("CredentialID must be deterministic")
	}
}

func TestResolveOAuthClient_EnvAndBundleExtraction(t *testing.T) {
	dir := t.TempDir()
	bundle := `var OAUTH_CLIENT_ID = "test-client-id.apps.googleusercontent.com"; var OAUTH_CLIENT_SECRET = "test-client-secret";`
	if err := os.WriteFile(filepath.Join(dir, "chunk-test.js"), []byte(bundle), 0o600); err != nil {
		t.Fatal(err)
	}
	extracted := ExtractOAuthClientFromDir(dir)
	if extracted == nil || extracted.ClientID != "test-client-id.apps.googleusercontent.com" || extracted.ClientSecret != "test-client-secret" {
		t.Fatalf("ExtractOAuthClientFromDir = %+v", extracted)
	}

	t.Setenv("USAGEBAR_GEMINI_OAUTH_CLIENT_ID", "env-id")
	t.Setenv("USAGEBAR_GEMINI_OAUTH_CLIENT_SECRET", "env-secret")
	fromEnv := ResolveOAuthClient()
	if fromEnv == nil || fromEnv.ClientID != "env-id" || fromEnv.ClientSecret != "env-secret" {
		t.Fatalf("ResolveOAuthClient(env) = %+v", fromEnv)
	}
}
