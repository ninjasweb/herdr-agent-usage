package update

import (
	"testing"

	"github.com/ninjasweb/herdr-agent-usage/internal/providers"
)

func TestAgentBadgeSlot_DerivesFromRegistry(t *testing.T) {
	cases := []struct {
		agent    string
		provider string
		wantKey  string
		wantVal  string
	}{
		{"claude", "claude", "agent_claude", "✻ claude"},
		{"agy", "antigravity", "agent_agy", "Λ antigravity"},
		{"antigravity", "antigravity", "agent_agy", "Λ antigravity"},
		{"codex", "codex", "agent_codex", "⌬ codex"},
		{"gemini", "gemini", "agent_gemini", "✦ gemini"},
		{"opencode", "deepseek", "agent_opencode", "▣ deepseek"},
		{"hermes", "hermes", "agent_hermes", "☤ hermes"},
		{"custom-cli", "", "agent_other", providers.DefaultBadgeIcon + " custom-cli"},
		{"", "", "", ""},
	}
	for _, tc := range cases {
		key, val := agentBadgeSlot(tc.agent, tc.provider)
		if key != tc.wantKey || val != tc.wantVal {
			t.Errorf("agentBadgeSlot(%q, %q) = (%q, %q), want (%q, %q)", tc.agent, tc.provider, key, val, tc.wantKey, tc.wantVal)
		}
	}
}

func TestWriteAgentBadgeTokens_PublishesOneAndClearsStale(t *testing.T) {
	sets := map[string]string{}
	clears := map[string]bool{}
	writer := metadataTokenWriter{
		set: func(_, _, name, value string) bool {
			sets[name] = value
			return true
		},
		clear: func(_, _, name string) bool {
			clears[name] = true
			return true
		},
	}
	current := map[string]string{
		"agent_claude": "✻ claude",
	}
	writeAgentBadgeTokensWith(writer, current, "pane-1", "gemini", "gemini", false, false)

	if sets["agent_gemini"] != "✦ gemini" {
		t.Fatalf("sets[agent_gemini] = %q, want ✦ gemini", sets["agent_gemini"])
	}
	if !clears["agent_claude"] {
		t.Fatalf("expected stale agent_claude to be cleared, clears=%v", clears)
	}
	if len(sets) != 1 {
		t.Fatalf("expected exactly one badge token set, got %v", sets)
	}
}
