package update

import (
	"strings"

	"github.com/ninjasweb/herdr-agent-usage/internal/providers"
)

const agentOtherTokenKey = "agent_other"

// agentBadgeTokenKeys derives the complete set of exclusive sidebar badge
// metadata keys from the canonical provider registry plus the unknown-agent
// fallback slot.
func agentBadgeTokenKeys() []string {
	keys := make([]string, 0, len(providers.Registrations)+1)
	for _, r := range providers.Registrations {
		keys = append(keys, "agent_"+r.Provider.AgentID())
	}
	keys = append(keys, agentOtherTokenKey)
	return keys
}

func agentBadgeSlot(agent, providerText string) (tokenKey, value string) {
	label := strings.TrimSpace(providerText)
	if label == "" {
		label = strings.TrimSpace(agent)
	}
	if label == "" {
		return "", ""
	}
	if reg, ok := providers.FindRegistration(agent); ok {
		icon := reg.BadgeIcon
		if icon == "" {
			icon = providers.DefaultBadgeIcon
		}
		// Pi routes to the underlying model provider (e.g. "claude"), which
		// would make its badge indistinguishable from Claude Code. Always
		// label it as PI.
		if reg.Provider.AgentID() == "pi" {
			label = "PI"
		}
		return "agent_" + reg.Provider.AgentID(), icon + " " + label
	}
	return agentOtherTokenKey, providers.DefaultBadgeIcon + " " + label
}

// writeAgentBadgeTokens publishes exactly one agent-specific icon+label token
// (e.g. $agent_claude = "✦ claude") and clears the rest so Herdr can colour
// each agent's icon independently in [ui.sidebar.agents].
func writeAgentBadgeTokens(current map[string]string, paneID, agent, providerText string, force, retainExistingOnEmpty bool) {
	writeAgentBadgeTokensWith(herdrMetadataTokenWriter, current, paneID, agent, providerText, force, retainExistingOnEmpty)
}

func writeAgentBadgeTokensWith(writer metadataTokenWriter, current map[string]string, paneID, agent, providerText string, force, retainExistingOnEmpty bool) {
	activeKey, value := agentBadgeSlot(agent, providerText)
	if retainExistingOnEmpty && value == "" {
		return
	}
	for _, key := range agentBadgeTokenKeys() {
		if key == activeKey {
			writeMetadataTokenWith(writer, current, paneID, key, value, force)
		} else {
			writeMetadataTokenWith(writer, current, paneID, key, "", force)
		}
	}
}
