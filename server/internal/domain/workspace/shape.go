package workspace

import (
	"encoding/json"
	"math"
)

// validateFields checks only documented UI fields while preserving arbitrary extension data.
func validateFields(fields map[string]json.RawMessage, kinds map[string]string) error {
	for name, kind := range kinds {
		raw, exists := fields[name]
		if !exists {
			continue
		}
		var value any
		if err := json.Unmarshal(raw, &value); err != nil {
			return Fail("invalid_story", "invalid JSON field: "+name)
		}
		valid := true
		switch kind {
		case "string":
			_, valid = value.(string)
		case "integer":
			n, ok := value.(float64)
			valid = ok && n == math.Trunc(n) && n >= math.MinInt32 && n <= math.MaxInt32
		case "strings":
			items, ok := value.([]any)
			valid = ok
			for _, item := range items {
				if _, ok := item.(string); !ok {
					valid = false
				}
			}
		case "objects":
			items, ok := value.([]any)
			valid = ok
			for _, item := range items {
				if _, ok := item.(map[string]any); !ok {
					valid = false
				}
			}
		case "ending":
			switch value.(type) {
			case nil, bool, string:
			default:
				valid = false
			}
		case "deltas":
			items, ok := value.(map[string]any)
			valid = ok
			for _, item := range items {
				n, ok := item.(float64)
				if !ok || n != math.Trunc(n) || n < math.MinInt32 || n > math.MaxInt32 {
					valid = false
				}
			}
		}
		if !valid {
			return Fail("invalid_story", "invalid "+kind+" field: "+name)
		}
	}
	return nil
}

// validateSceneShape rejects known malformed scene fields before they can break rendering.
func validateSceneShape(node map[string]json.RawMessage) error {
	return validateFields(node, map[string]string{"id": "string", "title": "string", "chapter": "string", "scene": "string", "poster": "string", "mediaId": "string", "type": "string", "text": "string", "autoNext": "string", "age": "integer", "year": "integer", "lines": "strings", "shots": "strings", "choices": "objects", "ending": "ending"})
}

// validateChoiceShape rejects malformed choice text, destinations and legacy numeric state rules.
func validateChoiceShape(choice map[string]json.RawMessage) error {
	return validateFields(choice, map[string]string{"id": "string", "text": "string", "detail": "string", "next": "string", "targetId": "string", "memory": "string", "requires": "deltas", "effect": "deltas"})
}
