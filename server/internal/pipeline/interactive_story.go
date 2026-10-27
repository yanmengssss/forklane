package pipeline

import (
	"encoding/json"
	"fmt"
	"strings"
)

// validateInteractiveStory checks that a generated graph offers varied choices and sustained routes.
func validateInteractiveStory(raw json.RawMessage, minimum int) error {
	var nodes map[string]struct {
		Ending   json.RawMessage `json:"ending"`
		AutoNext string          `json:"autoNext"`
		Choices  []struct {
			Text string `json:"text"`
			Next string `json:"next"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &nodes); err != nil {
		return fmt.Errorf("story graph is invalid: %w", err)
	}
	decisions := 0
	wideDecisions := 0
	endings := 0
	incoming := map[string]int{}
	for id, node := range nodes {
		ending := strings.TrimSpace(string(node.Ending))
		if ending != "" && ending != "null" && ending != "false" && ending != `""` {
			endings++
			continue
		}
		if node.AutoNext != "" || len(node.Choices) < 2 {
			return fmt.Errorf("node %s needs at least two player choices, not an automatic or single-choice continuation", id)
		}
		seen := map[string]bool{}
		for _, choice := range node.Choices {
			if strings.TrimSpace(choice.Text) == "" || choice.Next == "" || seen[choice.Next] {
				return fmt.Errorf("node %s needs distinct, named choice destinations", id)
			}
			seen[choice.Next] = true
			incoming[choice.Next]++
		}
		decisions++
		if len(node.Choices) >= 3 {
			wideDecisions++
		}
	}
	if minimum > 0 && decisions < minimum {
		return fmt.Errorf("story requires at least %d decision nodes; got %d", minimum, decisions)
	}
	if decisions >= 6 {
		requiredWide := (decisions + 5) / 6
		if wideDecisions < requiredWide {
			return fmt.Errorf("story has %d decision nodes but only %d with three or more choices; need at least %d where the situation supports distinct actions", decisions, wideDecisions, requiredWide)
		}
		requiredEndings := (decisions + 3) / 4
		if endings < requiredEndings {
			return fmt.Errorf("story has %d decision nodes but only %d endings; need at least %d distinct outcomes", decisions, endings, requiredEndings)
		}
		merges := 0
		for _, count := range incoming {
			if count > 1 {
				merges++
			}
		}
		maxMerges := (len(nodes) - 1) / 3
		if merges > maxMerges {
			return fmt.Errorf("story merges %d of %d destination nodes; keep at most %d shared destinations so choices retain distinct routes", merges, len(nodes)-1, maxMerges)
		}
	}
	return nil
}
