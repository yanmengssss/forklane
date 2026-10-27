package media

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestWriteSubtitles checks that captions follow speech times and cannot inject ASS commands.
func TestWriteSubtitles(t *testing.T) {
	work := t.TempDir()
	hasCaption, err := writeSubtitles(work, []narrationCue{{Text: "暴雨压城", Start: 0.1, End: 1.8}, {Text: "码头{\\b1}\n救援", Start: 2.12, End: 4.5}})
	if err != nil || !hasCaption {
		t.Fatalf("subtitle output: %v, %v", hasCaption, err)
	}
	data, err := os.ReadFile(filepath.Join(work, "captions.ass"))
	if err != nil {
		t.Fatal(err)
	}
	content := string(data)
	if !strings.Contains(content, "Dialogue: 0,0:00:00.10,0:00:01.80,Default,,0,0,0,,暴雨压城") || !strings.Contains(content, "Dialogue: 0,0:00:02.12,0:00:04.50,Default,,0,0,0,,码头｛＼b1｝ 救援") {
		t.Fatalf("caption timing or escaping is wrong: %s", content)
	}
	if _, err := os.Stat(filepath.Join(work, "NotoSansCJKsc-Regular.otf")); err != nil {
		t.Fatal(err)
	}
}

// TestSubtitleSegments keeps terminal punctuation with spoken text before sending it to TTS.
func TestSubtitleSegments(t *testing.T) {
	segments := subtitleSegments("你在码头尽头找到一艘被风浪撞歪的小艇。")
	if len(segments) != 1 || segments[0] != "你在码头尽头找到一艘被风浪撞歪的小艇。" {
		t.Fatalf("punctuation became a silent TTS request: %#v", segments)
	}
	segments = subtitleSegments("“天亮前必须确认所有人安全，尤其是还在海上的渔船。”")
	if len(segments) != 2 || !strings.HasSuffix(segments[1], "。”") {
		t.Fatalf("closing quote became a silent TTS request: %#v", segments)
	}
}
