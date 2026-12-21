package media

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

//go:embed fonts/NotoSansCJKsc-Regular.otf
var subtitleFont []byte

const subtitleStyle = "Style: Default,Noto Sans CJK SC,38,&H00FFFFFF,&H00FFFFFF,&H00101010,&H80000000,-1,0,0,0,100,100,0,0,1,2.5,1,2,35,35,40,1\n"

// writeSubtitles saves speech-aligned ASS captions and the bundled Chinese font for the renderer.
func writeSubtitles(work string, cues []narrationCue) (bool, error) {
	var events strings.Builder
	visibleCount := 0
	for _, cue := range cues {
		if cue.HideSubtitle {
			continue
		}
		text := safeSubtitle(cue.Text)
		if text == "" {
			continue
		}
		if color := speakerASSColor(cue.Speaker); color != "" {
			text = fmt.Sprintf("{\\c%s}%s", color, text)
		}
		text = cue.Style + text
		fmt.Fprintf(&events, "Dialogue: 0,%s,%s,Default,,0,0,0,,%s\n", assTime(cue.Start), assTime(cue.End), text)
		visibleCount++
	}
	if visibleCount == 0 {
		return false, nil
	}
	if err := os.WriteFile(filepath.Join(work, "NotoSansCJKsc-Regular.otf"), subtitleFont, 0600); err != nil {
		return false, err
	}
	header := "[Script Info]\nPlayResX: 1280\nPlayResY: 720\n[V4+ Styles]\nFormat: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding\n" + subtitleStyle + "[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n"
	return true, os.WriteFile(filepath.Join(work, "captions.ass"), []byte(header+events.String()), 0600)
}

// safeSubtitle removes ASS control characters and line breaks from model-authored text.
func safeSubtitle(value string) string {
	value = strings.TrimSpace(value)
	value = strings.NewReplacer("\r", " ", "\n", " ", "\\", "＼", "{", "｛", "}", "｝").Replace(value)
	return strings.Join(strings.Fields(value), " ")
}

// subtitleSegments keeps each burned caption near the reference video's short phrase length.
func subtitleSegments(value string) []string {
	segments := []string{}
	start := 0
	runes := []rune(value)
	for index, char := range runes {
		if strings.ContainsRune("，。！？；,!?;", char) {
			segments = appendSubtitleChunks(segments, string(runes[start:index+1]))
			start = index + 1
		}
	}
	if start < len(runes) {
		segments = appendSubtitleChunks(segments, string(runes[start:]))
	}
	if len(segments) == 0 && utf8.RuneCountInString(value) > 0 {
		segments = append(segments, value)
	}
	return mergeSilentSegments(segments)
}

// mergeSilentSegments attaches punctuation-only chunks to speech so TTS never receives a silent phrase.
func mergeSilentSegments(segments []string) []string {
	spoken := make([]string, 0, len(segments))
	prefix := ""
	for _, segment := range segments {
		hasSpeech := false
		for _, char := range segment {
			if unicode.IsLetter(char) || unicode.IsNumber(char) {
				hasSpeech = true
				break
			}
		}
		if !hasSpeech {
			if len(spoken) > 0 {
				spoken[len(spoken)-1] += segment
			} else {
				prefix += segment
			}
			continue
		}
		spoken = append(spoken, prefix+segment)
		prefix = ""
	}
	return spoken
}

// appendSubtitleChunks splits long phrases without exceeding 18 visible characters.
func appendSubtitleChunks(segments []string, phrase string) []string {
	runes := []rune(strings.TrimSpace(phrase))
	for len(runes) > 0 {
		count := min(18, len(runes))
		segments = append(segments, string(runes[:count]))
		runes = runes[count:]
	}
	return segments
}

// assTime formats a second offset as an ASS centisecond timestamp.
func assTime(seconds float64) string {
	centiseconds := int(seconds*100 + 0.5)
	return fmt.Sprintf("%d:%02d:%02d.%02d", centiseconds/360000, centiseconds/6000%60, centiseconds/100%60, centiseconds%100)
}
