package pipeline

import (
	"encoding/json"
	"fmt"

	workspace "server-greate/internal/domain/workspace"
)

// retainSceneAssets keeps attached assets on stable node IDs when a generated story omits them.
func retainSceneAssets(before, after json.RawMessage) (json.RawMessage, error) {
	var original, generated map[string]map[string]json.RawMessage
	if err := json.Unmarshal(before, &original); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(after, &generated); err != nil {
		return nil, err
	}
	for id, node := range generated {
		previous := original[id]
		for _, field := range []string{"poster", "mediaId", "shots", "scene", "text"} {
			if _, exists := node[field]; !exists && previous[field] != nil {
				node[field] = previous[field]
			}
		}
	}
	raw, err := json.Marshal(generated)
	if err != nil {
		return nil, err
	}
	raw, err = workspace.NormalizeStory(raw)
	if err != nil || !workspace.ValidateStory(raw).Valid {
		return nil, fmt.Errorf("generated story failed validation after asset preservation")
	}
	return raw, nil
}
