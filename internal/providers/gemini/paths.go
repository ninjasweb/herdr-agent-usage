/**
 * Resolves the paths to Gemini CLI's local stores.
 *
 * Gemini CLI keeps its state under ~/.gemini (or GEMINI_HOME when set):
 *   oauth_creds.json      OAuth access/refresh tokens from personal Google login
 *   google_accounts.json  active Google account email
 *   tmp/<project>/chats/  per-project session JSONL transcripts
 */
package gemini

import (
	"os"
	"path/filepath"
)

// ResolveGeminiHome returns Gemini CLI's home directory if it exists.
func ResolveGeminiHome() string {
	if dir := os.Getenv("GEMINI_HOME"); dir != "" {
		return regularDir(dir)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return regularDir(filepath.Join(home, ".gemini"))
}

// ResolveOAuthCredsPath returns ~/.gemini/oauth_creds.json if it exists.
func ResolveOAuthCredsPath() string {
	return ResolveOAuthCredsPathIn(ResolveGeminiHome())
}

// ResolveOAuthCredsPathIn returns oauth_creds.json under one Gemini home dir.
func ResolveOAuthCredsPathIn(geminiHome string) string {
	if geminiHome == "" {
		return ""
	}
	return regularFile(filepath.Join(geminiHome, "oauth_creds.json"))
}

// ResolveGoogleAccountsPathIn returns google_accounts.json under one Gemini home dir.
func ResolveGoogleAccountsPathIn(geminiHome string) string {
	if geminiHome == "" {
		return ""
	}
	return regularFile(filepath.Join(geminiHome, "google_accounts.json"))
}

func regularDir(path string) string {
	if st, err := os.Stat(path); err == nil && st.IsDir() {
		return path
	}
	return ""
}

func regularFile(path string) string {
	if st, err := os.Stat(path); err == nil && st.Mode().IsRegular() {
		return path
	}
	return ""
}
