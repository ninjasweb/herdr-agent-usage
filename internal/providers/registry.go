/**
 * UsageProvider registry for the supported agents.
 * To add a new agent, register it here and add a providers/<agent>/ directory.
 *
 * Every provider also declares its limits/billing capabilities, so dependent
 * dispatch tables in internal/limits can be checked against this one list
 * instead of duplicating the provider set. See Capability for the meaning of
 * each flag and registry_test.go for the exhaustiveness contract.
 */
package providers

import (
	"slices"
	"strings"

	"github.com/ninjasweb/herdr-agent-usage/internal/provider"
	"github.com/ninjasweb/herdr-agent-usage/internal/providers/antigravity"
	"github.com/ninjasweb/herdr-agent-usage/internal/providers/claude"
	"github.com/ninjasweb/herdr-agent-usage/internal/providers/codex"
	"github.com/ninjasweb/herdr-agent-usage/internal/providers/cursor"
	"github.com/ninjasweb/herdr-agent-usage/internal/providers/devin"
	"github.com/ninjasweb/herdr-agent-usage/internal/providers/gemini"
	"github.com/ninjasweb/herdr-agent-usage/internal/providers/grok"
	"github.com/ninjasweb/herdr-agent-usage/internal/providers/hermes"
	"github.com/ninjasweb/herdr-agent-usage/internal/providers/kilo"
	"github.com/ninjasweb/herdr-agent-usage/internal/providers/omp"
	"github.com/ninjasweb/herdr-agent-usage/internal/providers/opencode"
)

// Capability describes a limits/billing-relevant trait of a provider. This is
// a separate axis from UsageProvider (which is about context-usage
// resolution): every registered provider participates in context usage and
// pane-activity attribution identically, but not every provider owns its own
// rate-limit quota.
type Capability int

const (
	// CapOwnsSubscriptionQuota means the provider's own on-disk state directly
	// records subscription rate-limit windows, so internal/limits runs a
	// collector for it (see CollectAllProviderLimits's per-provider specs and
	// windowpool.go's slotForLimitID).
	CapOwnsSubscriptionQuota Capability = iota
	// CapRoutesToCollector means the provider never records its own quota.
	// Its session data may report a backend id that maps to another
	// provider's collector instead (see SubscriptionRouteForProviderAuth in
	// internal/limits). Currently OMP and Pi: both can run through an
	// OpenCode Go or Grok login without owning either quota themselves.
	CapRoutesToCollector
	// CapContextOnly means the provider reports context usage but owns no
	// rate-limit quota and routes to no other provider's collector. Its panes
	// get a $context row, an empty $limit, and no block in the Agent Usage
	// panel. Currently Cursor: context occupancy arrives through the CLI
	// statusLine, while plan windows stay server-side with no local or
	// documented API surface to collect them from.
	CapContextOnly
	// CapSubscriptionOnly means every session on this provider bills the
	// account's plan: the product offers no per-session backend choice, so
	// no vendor billing route exists for an adapter to classify. Shared
	// billing classification reads this capability rather than branching on
	// the provider id — a session on such a provider is subscription the
	// moment it exists. Currently Devin, whose plan overage is still
	// subscription-class spend.
	CapSubscriptionOnly
)

// DefaultBadgeIcon is the fallback sidebar glyph for agents not present in
// Registrations.
const DefaultBadgeIcon = "▪"

// Registration pairs one provider with its declared capabilities and display metadata.
type Registration struct {
	Provider     provider.UsageProvider
	Capabilities []Capability
	BadgeIcon    string
	Aliases      []string
}

// Has reports whether this registration declares cap.
func (r Registration) Has(cap Capability) bool {
	return slices.Contains(r.Capabilities, cap)
}

// Registrations is the canonical source of truth for every supported agent
// and what it does at the limits/billing layer. Adding a provider here (with
// no capabilities) is caught by TestRegistrations_EveryProviderHasACapability;
// declaring CapOwnsSubscriptionQuota or CapRoutesToCollector without wiring
// the matching internal/limits table is caught by that table's own
// exhaustiveness test (see internal/limits/provider_contract_test.go).
var Registrations = []Registration{
	{Provider: antigravity.Provider, Capabilities: []Capability{CapOwnsSubscriptionQuota}, BadgeIcon: "◈", Aliases: []string{"antigravity"}},
	{Provider: claude.Provider, Capabilities: []Capability{CapOwnsSubscriptionQuota}, BadgeIcon: "✦"},
	{Provider: codex.Provider, Capabilities: []Capability{CapOwnsSubscriptionQuota}, BadgeIcon: "⬢"},
	{Provider: cursor.Provider, Capabilities: []Capability{CapContextOnly}, BadgeIcon: DefaultBadgeIcon},
	{Provider: devin.Provider, Capabilities: []Capability{CapOwnsSubscriptionQuota, CapSubscriptionOnly}, BadgeIcon: DefaultBadgeIcon},
	{Provider: gemini.Provider, Capabilities: []Capability{CapOwnsSubscriptionQuota, CapSubscriptionOnly}, BadgeIcon: "✧"},
	{Provider: grok.Provider, Capabilities: []Capability{CapOwnsSubscriptionQuota}, BadgeIcon: DefaultBadgeIcon},
	{Provider: hermes.Provider, Capabilities: []Capability{CapContextOnly}, BadgeIcon: "⚡"},
	{Provider: kilo.Provider, Capabilities: []Capability{CapOwnsSubscriptionQuota}, BadgeIcon: DefaultBadgeIcon},
	{Provider: omp.Provider, Capabilities: []Capability{CapRoutesToCollector}, BadgeIcon: DefaultBadgeIcon},
	{Provider: omp.PiProvider, Capabilities: []Capability{CapRoutesToCollector}, BadgeIcon: DefaultBadgeIcon},
	{Provider: opencode.Provider, Capabilities: []Capability{CapOwnsSubscriptionQuota}, BadgeIcon: "◩"},
}

// All registered providers.
var All = allProviders()

func allProviders() []provider.UsageProvider {
	out := make([]provider.UsageProvider, len(Registrations))
	for i, r := range Registrations {
		out[i] = r.Provider
	}
	return out
}

// FindRegistration returns the Registration matching agentID (case-insensitive,
// including declared Aliases).
func FindRegistration(agentID string) (Registration, bool) {
	normalized := strings.ToLower(strings.TrimSpace(agentID))
	if normalized == "" {
		return Registration{}, false
	}
	for _, r := range Registrations {
		if strings.EqualFold(r.Provider.AgentID(), normalized) {
			return r, true
		}
		for _, alias := range r.Aliases {
			if strings.EqualFold(alias, normalized) {
				return r, true
			}
		}
	}
	return Registration{}, false
}

// FindProvider returns the provider for agentId, or nil when unregistered.
func FindProvider(agentID string) provider.UsageProvider {
	for _, p := range All {
		if p.AgentID() == agentID {
			return p
		}
	}
	return nil
}

// IDsWithCapability returns the AgentID of every registered provider
// declaring cap, in registration order.
func IDsWithCapability(cap Capability) []string {
	var ids []string
	for _, r := range Registrations {
		if r.Has(cap) {
			ids = append(ids, r.Provider.AgentID())
		}
	}
	return ids
}

// ProviderHasCapability reports whether the registered provider for agentID
// declares cap; unregistered ids report false.
func ProviderHasCapability(agentID string, cap Capability) bool {
	for _, r := range Registrations {
		if r.Provider.AgentID() == agentID {
			return r.Has(cap)
		}
	}
	return false
}
