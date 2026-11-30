/**
 * Reads Gemini CLI's OAuth credential store (~/.gemini/oauth_creds.json)
 * and active account metadata (~/.gemini/google_accounts.json).
 *
 * Tokens are never logged or written to usagebar's cache; CredentialID
 * exposes a one-way SHA-256 handle for cache scoping.
 */
package gemini

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

// OAuthClient holds the installed-app OAuth client credentials used to refresh
// Gemini CLI access tokens when the cached access_token has expired.
type OAuthClient struct {
	ClientID     string
	ClientSecret string
}

var (
	oauthClientIDRe     = regexp.MustCompile(`OAUTH_CLIENT_ID\s*=\s*["']([^"']+)["']`)
	oauthClientSecretRe = regexp.MustCompile(`OAUTH_CLIENT_SECRET\s*=\s*["']([^"']+)["']`)
)

// ResolveOAuthClient locates the OAuth client credentials for refreshing
// Gemini CLI tokens without embedding any secret literal in this repository.
// It prefers USAGEBAR_GEMINI_OAUTH_CLIENT_ID / USAGEBAR_GEMINI_OAUTH_CLIENT_SECRET
// and otherwise extracts the installed-app constants from the local `gemini`
// CLI installation on PATH.
func ResolveOAuthClient() *OAuthClient {
	id := strings.TrimSpace(os.Getenv("USAGEBAR_GEMINI_OAUTH_CLIENT_ID"))
	secret := strings.TrimSpace(os.Getenv("USAGEBAR_GEMINI_OAUTH_CLIENT_SECRET"))
	if id != "" && secret != "" {
		return &OAuthClient{ClientID: id, ClientSecret: secret}
	}
	binPath, err := exec.LookPath("gemini")
	if err != nil {
		return nil
	}
	resolved, err := filepath.EvalSymlinks(binPath)
	if err != nil {
		resolved = binPath
	}
	bundleDir := filepath.Dir(resolved)
	if client := ExtractOAuthClientFromDir(bundleDir); client != nil {
		return client
	}
	// Unbundled installs keep oauth2.js under node_modules/@google/gemini-cli-core.
	coreOAuth := filepath.Join(filepath.Dir(bundleDir), "node_modules", "@google", "gemini-cli-core", "dist", "src", "code_assist")
	return ExtractOAuthClientFromDir(coreOAuth)
}

// ExtractOAuthClientFromDir scans .js files directly inside dir for Gemini CLI's
// OAUTH_CLIENT_ID and OAUTH_CLIENT_SECRET declarations.
func ExtractOAuthClientFromDir(dir string) *OAuthClient {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".js") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			continue
		}
		idMatch := oauthClientIDRe.FindSubmatch(raw)
		if idMatch == nil {
			continue
		}
		secretMatch := oauthClientSecretRe.FindSubmatch(raw)
		if secretMatch == nil {
			continue
		}
		id := strings.TrimSpace(string(idMatch[1]))
		secret := strings.TrimSpace(string(secretMatch[1]))
		if id != "" && secret != "" {
			return &OAuthClient{ClientID: id, ClientSecret: secret}
		}
	}
	return nil
}

// Credentials holds the OAuth tokens Gemini CLI persisted on disk.
type Credentials struct {
	AccessToken  string
	RefreshToken string
	ExpiryDateMs int64
	ActiveEmail  string
}

type oauthCredsFile struct {
	AccessToken  string  `json:"access_token"`
	RefreshToken string  `json:"refresh_token"`
	ExpiryDate   float64 `json:"expiry_date"`
}

type googleAccountsFile struct {
	Active string `json:"active"`
}

// LoadCredentials reads oauth_creds.json (and optional sibling google_accounts.json).
// Returns nil when no usable credential is present.
func LoadCredentials(credsPath string) *Credentials {
	if credsPath == "" {
		return nil
	}
	raw, err := os.ReadFile(credsPath)
	if err != nil {
		return nil
	}
	var parsed oauthCredsFile
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil
	}
	if strings.TrimSpace(parsed.AccessToken) == "" && strings.TrimSpace(parsed.RefreshToken) == "" {
		return nil
	}
	creds := &Credentials{
		AccessToken:  strings.TrimSpace(parsed.AccessToken),
		RefreshToken: strings.TrimSpace(parsed.RefreshToken),
		ExpiryDateMs: int64(parsed.ExpiryDate),
	}
	// Best-effort read of sibling google_accounts.json for account display.
	if idx := strings.LastIndex(credsPath, string(os.PathSeparator)); idx > 0 {
		accountsPath := ResolveGoogleAccountsPathIn(credsPath[:idx])
		if accountsPath != "" {
			if accRaw, err := os.ReadFile(accountsPath); err == nil {
				var acc googleAccountsFile
				if json.Unmarshal(accRaw, &acc) == nil {
					creds.ActiveEmail = strings.TrimSpace(acc.Active)
				}
			}
		}
	}
	return creds
}

// CredentialID returns a stable, non-reversible identifier for a Gemini login.
func CredentialID(c *Credentials) string {
	if c == nil {
		return ""
	}
	seed := c.RefreshToken
	if seed == "" {
		seed = c.AccessToken
	}
	sum := sha256.Sum256([]byte("gemini\000" + seed + "\000" + strings.ToLower(c.ActiveEmail)))
	return "gemini:" + hex.EncodeToString(sum[:])
}
