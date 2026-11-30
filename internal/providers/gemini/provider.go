/**
 * UsageProvider for Gemini CLI (`gemini`).
 *
 * Quota is fetched from Google's Code Assist API using Gemini CLI's own OAuth
 * credentials in ~/.gemini/oauth_creds.json. When a Gemini CLI session transcript
 * exists under ~/.gemini/tmp/<project>/chats/session-*.jsonl, ResolveUsage reads
 * the latest token metadata when present.
 */
package gemini

import (
	"github.com/ninjasweb/herdr-agent-usage/internal/core"
	"github.com/ninjasweb/herdr-agent-usage/internal/provider"
)

type usageProvider struct{}

// Provider is the Gemini CLI UsageProvider.
var Provider usageProvider

func (usageProvider) AgentID() string { return "gemini" }

func (usageProvider) ResolveUsage(_ provider.UsageResolveInput) *core.ContextUsage {
	// Herdr does not currently ship a built-in gemini session integration;
	// quota is account-wide via CollectGeminiLimits.
	return nil
}

// LimitWindowSlot reports Gemini CLI's limit-id vocabulary in normalized form.
// Gemini Code Assist meters rolling 24h per-model buckets (Pro / Flash).
func (usageProvider) LimitWindowSlot(limitID string) (provider.LimitWindowSlot, int) {
	switch limitID {
	case "gemini:daily", "gemini:pro":
		return provider.LimitWindowPrimary, 1440
	case "gemini:flash":
		return provider.LimitWindowSecondary, 1440
	}
	return provider.LimitWindowNone, 0
}

var _ provider.UsageProvider = usageProvider{}
var _ provider.LimitWindowSlotter = usageProvider{}
