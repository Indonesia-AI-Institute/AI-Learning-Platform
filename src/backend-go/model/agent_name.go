package model

import (
	"strconv"
	"strings"
)

// AgentNameMax is the longest tutor agent name (tutor_agents.name).
const AgentNameMax = 120

// AgentNameKey is how two agent names are compared for uniqueness (PRD
// p.8, AGENT-FIELDS; migration 00004): case and outer spaces ignored.
func AgentNameKey(name string) string { return strings.ToLower(strings.TrimSpace(name)) }

// UniqueAgentName is base when no name in taken (keyed by AgentNameKey)
// has it, else "<base> (2)", "<base> (3)" ... the first that is free, with
// base cut so the whole name fits AgentNameMax (WP-17, D-043 Q-e).
func UniqueAgentName(base string, taken map[string]bool) string {
	base = strings.TrimSpace(base)
	if !taken[AgentNameKey(base)] {
		return fit(base, "")
	}
	for n := 2; ; n++ {
		name := fit(base, " ("+strconv.Itoa(n)+")")
		if !taken[AgentNameKey(name)] {
			return name
		}
	}
}

// fit cuts base so base+suffix has at most AgentNameMax characters.
func fit(base, suffix string) string {
	r := []rune(base)
	if keep := AgentNameMax - len([]rune(suffix)); len(r) > keep {
		r = r[:keep]
	}
	return strings.TrimSpace(string(r)) + suffix
}
