package pipeline

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	d "server-greate/internal/domain/runtime"
)

const maxStyleAnchorRunes = 600

type referenceDescriptor struct {
	Index      int
	IsBaseShot bool
	Kind       string
	Name       string
	AssetID    string
}

// extractStyleAnchor reads a reusable project-wide style anchor from an art-direction deliverable.
func extractStyleAnchor(content json.RawMessage) string {
	if len(content) == 0 {
		return ""
	}
	var doc struct {
		StyleGuide json.RawMessage `json:"styleGuide"`
	}
	if err := json.Unmarshal(content, &doc); err != nil || len(doc.StyleGuide) == 0 {
		return ""
	}
	var asString string
	if err := json.Unmarshal(doc.StyleGuide, &asString); err == nil {
		return clampAnchor(asString)
	}
	var guide struct {
		StyleAnchor string `json:"styleAnchor"`
		Anchor      string `json:"anchor"`
	}
	if err := json.Unmarshal(doc.StyleGuide, &guide); err != nil {
		return ""
	}
	if strings.TrimSpace(guide.StyleAnchor) != "" {
		return clampAnchor(guide.StyleAnchor)
	}
	return clampAnchor(guide.Anchor)
}

func clampAnchor(raw string) string {
	text := strings.TrimSpace(raw)
	if text == "" {
		return ""
	}
	if utf8.RuneCountInString(text) <= maxStyleAnchorRunes {
		return text
	}
	runes := []rune(text)
	return strings.TrimSpace(string(runes[:maxStyleAnchorRunes]))
}

// describeReferenceJob inspects a reference image job to label its role for the image editor.
func describeReferenceJob(index int, refJob d.Job, isBaseShot bool) referenceDescriptor {
	desc := referenceDescriptor{Index: index, IsBaseShot: isBaseShot}
	var in d.GenerationInput
	if err := json.Unmarshal(refJob.Input, &in); err == nil {
		desc.Kind = strings.TrimSpace(in.AssetKind)
		desc.Name = strings.TrimSpace(in.AssetName)
		desc.AssetID = strings.TrimSpace(in.AssetID)
	}
	return desc
}

// composeImagePrompt injects reference-image index bindings and the project style anchor without duplicating existing blocks.
func composeImagePrompt(rawPrompt, styleAnchor string, refs []referenceDescriptor) string {
	prompt := strings.TrimSpace(rawPrompt)
	styleAnchor = strings.TrimSpace(styleAnchor)
	if prompt == "" {
		return rawPrompt
	}

	var sections []string
	lowerPrompt := strings.ToLower(prompt)

	if len(refs) > 0 && !strings.Contains(lowerPrompt, "image 1:") {
		lines := make([]string, 0, len(refs)+2)
		hasBaseShot := false
		for _, ref := range refs {
			if ref.IsBaseShot {
				hasBaseShot = true
				break
			}
		}
		if hasBaseShot {
			lines = append(lines, "Refine the existing storyboard frame using the attached reference images in exact order:")
		} else {
			lines = append(lines, "Use the attached reference images in exact order:")
		}
		for _, ref := range refs {
			lines = append(lines, "- "+formatReferenceLine(ref))
		}
		if hasBaseShot {
			lines = append(lines, "Strict refinement rule: Keep the exact camera framing, pose, and scene layout from Image 1; ONLY correct drifted character face, hair, outfit, or prop details to match the asset reference images.")
		}
		sections = append(sections, strings.Join(lines, "\n"))
	}

	if styleAnchor != "" && !strings.Contains(lowerPrompt, "[style anchor]") && !strings.Contains(lowerPrompt, strings.ToLower(styleAnchor)) {
		sections = append(sections, "[STYLE ANCHOR]\n"+styleAnchor)
	}

	if len(sections) == 0 {
		return rawPrompt
	}
	sections = append(sections, prompt)
	return strings.Join(sections, "\n\n")
}

func formatReferenceLine(ref referenceDescriptor) string {
	label := ref.Name
	if label == "" {
		label = ref.AssetID
	}
	if ref.IsBaseShot {
		return fmt.Sprintf("Image %d: Existing storyboard frame to refine (preserve exact composition, camera angle, pose, and background).", ref.Index)
	}
	switch ref.Kind {
	case "character":
		if label != "" {
			return fmt.Sprintf("Image %d: Character reference for %q (MUST preserve exact face, hairstyle, proportions, and outfit; do NOT copy any plain studio background).", ref.Index, label)
		}
		return fmt.Sprintf("Image %d: Character reference (MUST preserve exact face, hairstyle, proportions, and outfit; do NOT copy any plain studio background).", ref.Index)
	case "location":
		if label != "" {
			return fmt.Sprintf("Image %d: Location reference for %q (MUST preserve exact architectural layout, materials, and landmarks).", ref.Index, label)
		}
		return fmt.Sprintf("Image %d: Location reference (MUST preserve exact architectural layout, materials, and landmarks).", ref.Index)
	case "prop":
		if label != "" {
			return fmt.Sprintf("Image %d: Prop reference for %q (MUST preserve exact shape, color, and material).", ref.Index, label)
		}
		return fmt.Sprintf("Image %d: Prop reference (MUST preserve exact shape, color, and material).", ref.Index)
	default:
		if label != "" {
			return fmt.Sprintf("Image %d: Visual reference for %q (maintain consistent visual identity and art style).", ref.Index, label)
		}
		return fmt.Sprintf("Image %d: Visual reference (maintain consistent visual identity and art style).", ref.Index)
	}
}
