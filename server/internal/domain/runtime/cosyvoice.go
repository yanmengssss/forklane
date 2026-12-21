package runtime

import (
	"regexp"
	"strings"
	"unicode"
)

const CosyPlus = "cosyvoice-v3.5-plus"
const CosyFlash = "cosyvoice-v3.5-flash"

var voiceSuffix = regexp.MustCompile("^[a-zA-Z0-9_-]{1,160}$")

// CosyModel derives the model bound to a Bailian designed or cloned voice ID.
func CosyModel(id string) string {
	for _, m := range []string{CosyPlus, CosyFlash} {
		if suffix, ok := strings.CutPrefix(id, m+"-"); ok && voiceSuffix.MatchString(suffix) {
			return m
		}
	}
	return ""
}

// ValidInstruction enforces the 100-character limit with each Han character counted twice.
func ValidInstruction(value string) bool {
	n := 0
	for _, r := range value {
		n++
		if unicode.Is(unicode.Han, r) {
			n++
		}
		if n > 100 {
			return false
		}
	}
	return true
}
