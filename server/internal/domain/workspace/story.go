package workspace

import (
	"encoding/json"
	"fmt"
	"sort"
)

// NormalizeStory preserves arbitrary scene data and assigns stable identifiers to legacy choices.
func NormalizeStory(raw json.RawMessage) (json.RawMessage, error) {
	var nodes map[string]map[string]json.RawMessage
	if len(raw) == 0 {
		raw = json.RawMessage(`{}`)
	}
	if err := json.Unmarshal(raw, &nodes); err != nil || nodes == nil {
		return nil, Fail("invalid_story", "story must be an object of scene objects")
	}
	if len(nodes) > MaxStoryNodes {
		return nil, Fail("invalid_story", fmt.Sprintf("story exceeds %d nodes", MaxStoryNodes))
	}
	ids := map[string]bool{}
	for key, node := range nodes {
		if node == nil || key == "" {
			return nil, Fail("invalid_story", "scene must be an object with a nonempty key")
		}
		if err := validateSceneShape(node); err != nil {
			return nil, err
		}
		if _, ok := node["lines"]; !ok {
			node["lines"] = json.RawMessage(`[]`)
		}
		var choices []map[string]json.RawMessage
		if v, ok := node["choices"]; ok {
			if err := json.Unmarshal(v, &choices); err != nil {
				return nil, Fail("invalid_story", "choices must be an array of objects")
			}
		}
		if len(choices) > 6 {
			return nil, Fail("invalid_story", "scene exceeds six choices")
		}
		for _, choice := range choices {
			if choice == nil {
				return nil, Fail("invalid_story", "choice must be an object")
			}
			if err := validateChoiceShape(choice); err != nil {
				return nil, err
			}
			var id string
			if v, ok := choice["id"]; ok {
				if json.Unmarshal(v, &id) != nil {
					return nil, Fail("invalid_story", "choice id must be a string")
				}
			}
			if id == "" {
				id = ID()
				choice["id"], _ = json.Marshal(id)
			}
			if ids[id] {
				return nil, Fail("invalid_story", "duplicate choice id")
			}
			ids[id] = true
		}
		if _, ok := node["choices"]; ok {
			node["choices"], _ = json.Marshal(choices)
		}
	}
	out, err := json.Marshal(nodes)
	if err == nil {
		for _, issue := range ValidateStory(out).Issues {
			if issue.Code == "cycle" || issue.Code == "invalid_shape" {
				return nil, Fail("invalid_story", issue.Message)
			}
		}
	}
	return out, err
}

// ValidateStory reports editable draft problems without executing any story expressions.
func ValidateStory(raw json.RawMessage) Validation {
	result := Validation{Valid: true, Complete: true, Issues: []Issue{}}
	add := func(code, node, message string) {
		result.Valid = false
		result.Issues = append(result.Issues, Issue{code, node, message})
	}
	var nodes map[string]struct {
		Type     string          `json:"type"`
		Ending   json.RawMessage `json:"ending"`
		AutoNext string          `json:"autoNext"`
		Choices  []struct {
			Next       string          `json:"next"`
			TargetID   string          `json:"targetId"`
			Requires   json.RawMessage `json:"requires"`
			Conditions json.RawMessage `json:"conditions"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &nodes); err != nil {
		add("invalid_shape", "", err.Error())
		return result
	}
	if len(nodes) == 0 {
		add("empty_story", "", "story has no nodes")
		return result
	}
	if len(nodes) > MaxStoryNodes {
		add("node_limit", "", fmt.Sprintf("story exceeds %d nodes", MaxStoryNodes))
		return result
	}
	if _, ok := nodes["start"]; !ok {
		add("missing_start", "", "story requires the start node")
	}
	adjacency := map[string][]string{}
	keys := make([]string, 0, len(nodes))
	for key := range nodes {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		node := nodes[key]
		ending := isEnding(node.Type, node.Ending)
		if ending && (len(node.Choices) > 0 || node.AutoNext != "") {
			add("ending_has_exit", key, "ending cannot have outgoing choices")
		}
		if !ending && len(node.Choices) == 0 && node.AutoNext == "" {
			add("missing_exit", key, "scene has no outgoing choice")
		}
		targets := []string{}
		if node.AutoNext != "" {
			targets = append(targets, node.AutoNext)
		}
		for _, choice := range node.Choices {
			target := choice.Next
			if target == "" {
				target = choice.TargetID
			}
			targets = append(targets, target)
		}
		for _, target := range targets {
			if _, ok := nodes[target]; !ok {
				add("missing_target", key, fmt.Sprintf("target %q does not exist", target))
			} else {
				adjacency[key] = append(adjacency[key], target)
			}
		}
	}
	colors := map[string]int{}
	var visit func(string)
	visit = func(key string) {
		if colors[key] == 1 {
			add("cycle", key, "story contains a cycle")
			return
		}
		if colors[key] == 2 {
			return
		}
		colors[key] = 1
		for _, target := range adjacency[key] {
			visit(target)
		}
		colors[key] = 2
	}
	for _, key := range keys {
		visit(key)
	}
	reached := map[string]bool{}
	var reach func(string)
	reach = func(key string) {
		if reached[key] {
			return
		}
		reached[key] = true
		for _, target := range adjacency[key] {
			reach(target)
		}
	}
	reach("start")
	for _, key := range keys {
		if !reached[key] {
			add("unreachable", key, "node is unreachable from start")
		}
	}
	if result.Valid {
		return validateStates(raw, 50000)
	}
	return result
}
