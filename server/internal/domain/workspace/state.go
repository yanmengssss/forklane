package workspace

import (
	"encoding/json"
	"fmt"
	"sort"
)

type stateChoice struct {
	Next       string          `json:"next"`
	TargetID   string          `json:"targetId"`
	Requires   map[string]int  `json:"requires"`
	Effect     map[string]int  `json:"effect"`
	Conditions json.RawMessage `json:"conditions"`
	Effects    json.RawMessage `json:"effects"`
}
type stateNode struct {
	Type     string          `json:"type"`
	Ending   json.RawMessage `json:"ending"`
	AutoNext string          `json:"autoNext"`
	Choices  []stateChoice   `json:"choices"`
}
type storyState struct {
	Node   string
	Values [4]int
}

var variableIndex = map[string]int{"money": 0, "skill": 1, "kin": 2, "energy": 3}

// isEnding recognizes explicit ending nodes and truthy legacy boolean or string ending markers.
func isEnding(kind string, raw json.RawMessage) bool {
	if kind == "ending" || string(raw) == "true" {
		return true
	}
	var label string
	return json.Unmarshal(raw, &label) == nil && label != ""
}

// stepChoice evaluates legacy lower bound conditions then applies clamped integer deltas from the same old state.
func stepChoice(old [4]int, choice stateChoice) ([4]int, bool) {
	for name, required := range choice.Requires {
		if old[variableIndex[name]] < required {
			return old, false
		}
	}
	next := old
	for name, delta := range choice.Effect {
		index := variableIndex[name]
		if delta > 7-old[index] {
			next[index] = 7
		} else if delta < -old[index] {
			next[index] = 0
		} else {
			next[index] = old[index] + delta
		}
	}
	return next, true
}

// validateStates explores the bounded legacy state space and reports unsupported rules or exhaustion explicitly.
func validateStates(raw json.RawMessage, limit int) Validation {
	result := Validation{Valid: true, Complete: true, Issues: []Issue{}}
	var nodes map[string]stateNode
	if err := json.Unmarshal(raw, &nodes); err != nil {
		return Validation{Valid: false, Complete: true, Issues: []Issue{{Code: "invalid_state_rule", Message: "requires and effect must contain integer values"}}}
	}
	keys := make([]string, 0, len(nodes))
	for id := range nodes {
		keys = append(keys, id)
	}
	sort.Strings(keys)
	for _, id := range keys {
		for _, choice := range nodes[id].Choices {
			if (len(choice.Conditions) > 0 && string(choice.Conditions) != "null") || (len(choice.Effects) > 0 && string(choice.Effects) != "null") {
				result.Complete = false
				result.Issues = append(result.Issues, Issue{Code: "unsupported_rule", NodeID: id, Message: "conditions/effects expressions are not supported by the legacy validator"})
			}
			for _, values := range []map[string]int{choice.Requires, choice.Effect} {
				for name := range values {
					if _, ok := variableIndex[name]; !ok {
						result.Complete = false
						result.Issues = append(result.Issues, Issue{Code: "unsupported_variable", NodeID: id, Message: "unknown variable: " + name})
					}
				}
			}
		}
	}
	if !result.Complete {
		return result
	}
	queue := []storyState{{Node: "start", Values: [4]int{3, 1, 3, 3}}}
	seen := map[storyState]bool{}
	endings := map[string]bool{}
	dead := map[string]bool{}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		if seen[current] {
			continue
		}
		if len(seen) >= limit {
			result.Complete = false
			result.Issues = append(result.Issues, Issue{Code: "state_limit", Message: fmt.Sprintf("validation stopped after %d states", limit)})
			return result
		}
		seen[current] = true
		node := nodes[current.Node]
		if isEnding(node.Type, node.Ending) {
			endings[current.Node] = true
			continue
		}
		available := 0
		if node.AutoNext != "" {
			queue = append(queue, storyState{Node: node.AutoNext, Values: current.Values})
			available++
		}
		for _, choice := range node.Choices {
			values, allowed := stepChoice(current.Values, choice)
			if !allowed {
				continue
			}
			target := choice.Next
			if target == "" {
				target = choice.TargetID
			}
			queue = append(queue, storyState{Node: target, Values: values})
			available++
		}
		if available == 0 && !dead[current.Node] {
			dead[current.Node] = true
			result.Valid = false
			result.Issues = append(result.Issues, Issue{Code: "state_deadlock", NodeID: current.Node, Message: fmt.Sprintf("no available choice at state %v", current.Values)})
		}
	}
	for _, id := range keys {
		node := nodes[id]
		if (isEnding(node.Type, node.Ending)) && !endings[id] {
			result.Valid = false
			result.Issues = append(result.Issues, Issue{Code: "unreachable_ending", NodeID: id, Message: "no valid state path reaches this ending"})
		}
	}
	return result
}
