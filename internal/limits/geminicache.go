/**
 * Gemini CLI's binding of the shared account-quota cache (quotacache.go).
 *
 * Only the resolved ProviderLimits is stored — never OAuth tokens — keyed by
 * the login's hashed identity (CredentialID).
 */
package limits

import (
	"os"
	"path/filepath"
)

const (
	geminiCacheSuccessTTLMs = 120_000
	geminiCacheFailureTTLMs = 600_000
)

type geminiCacheEntry = quotaCacheEntry

const (
	geminiOutcomeFetched = quotaOutcomeFetched
	geminiOutcomeFailed  = quotaOutcomeFailed
)

var geminiQuotaCache = quotaCache{
	path:         geminiCachePath,
	successTTLMs: geminiCacheSuccessTTLMs,
	failureTTLMs: geminiCacheFailureTTLMs,
}

func geminiCachePath() string {
	if v := os.Getenv("USAGEBAR_GEMINI_CACHE_PATH"); v != "" {
		return v
	}
	return filepath.Join(historyBaseDir(), "gemini-quota.json")
}

func readGeminiCache() (geminiCacheEntry, bool) { return geminiQuotaCache.read() }

func saveGeminiCache(entry geminiCacheEntry) { geminiQuotaCache.save(entry) }

func cachedGeminiLimits(entry geminiCacheEntry, accountID string, nowMs int64) (ProviderLimits, bool) {
	return geminiQuotaCache.replay(entry, accountID, nowMs)
}
