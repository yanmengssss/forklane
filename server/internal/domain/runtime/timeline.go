package runtime

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

const MaxVideoFrames = 64
const MaxAudioBytes = 32 << 20

type VideoEdit struct {
	Tracks []TrackClip `json:"tracks"`
}
type TrackClip struct {
	Instruction string `json:"instruction,omitempty"`
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	StartMs     int    `json:"startMs"`
	DurationMs  int    `json:"durationMs"`
	OffsetMs    int    `json:"offsetMs,omitempty"`
	FadeInMs    int    `json:"fadeInMs,omitempty"`
	FadeOutMs   int    `json:"fadeOutMs,omitempty"`
	Volume      int    `json:"volume"`
	Muted       bool   `json:"muted,omitempty"`
	Asset       string `json:"asset,omitempty"`
	Name        string `json:"name,omitempty"`
	Preset      string `json:"preset,omitempty"`
	Speaker     string `json:"speaker,omitempty"`
	Voice       string `json:"voice,omitempty"`
	Rate        string `json:"rate,omitempty"`
	Pitch       string `json:"pitch,omitempty"`
	Emotion     string `json:"emotion,omitempty"`
	Text        string `json:"text,omitempty"`
	Color       string `json:"color,omitempty"`
	Size        int    `json:"size,omitempty"`
	Position    string `json:"position,omitempty"`
	Font        string `json:"font,omitempty"`
}
type Timeline struct {
	Version int          `json:"version"`
	Frames  []VideoFrame `json:"frames"`
	Audio   VideoAudio   `json:"audio"`
}

var audioAsset = regexp.MustCompile(`^[0-9a-f]{64}\.(mp3|wav)$`)
var textColor = regexp.MustCompile(`^#[a-fA-F0-9]{6}$`)

// ValidAudioAsset only accepts content-addressed audio names without owner or path components.
func ValidAudioAsset(id string) bool { return audioAsset.MatchString(id) }

// ValidateEdit checks the independent clock and whitelists all rendering options.
func ValidateEdit(frames []VideoFrame, edit *VideoEdit) error {
	if edit == nil || len(frames) == 0 || len(frames) > MaxVideoFrames || len(edit.Tracks) > 256 {
		return Fail("invalid", "剪辑工程需要 1 至 64 个画面，最多 256 个其他片段")
	}
	ids := map[string]bool{}
	total := 0
	for _, f := range frames {
		if f.ClipID == "" || ids[f.ClipID] || len(f.ClipID) > 128 || f.DurationMs < 100 || f.DurationMs > 60000 || f.ImageJobID == "" || f.ShotID == "" {
			return Fail("invalid", "画面 ID 或时长无效")
		}
		if (f.Motion != "" && f.Motion != "in" && f.Motion != "out") || (f.Transition != "" && f.Transition != "fade") {
			return Fail("invalid", "画面效果无效")
		}
		total += f.DurationMs
		ids[f.ClipID] = true
	}
	if total > 600000 {
		return Fail("invalid", "单节点时间轴最多 10 分钟")
	}
	for _, c := range edit.Tracks {
		if c.ID == "" || len(c.ID) > 128 || ids[c.ID] || c.StartMs < 0 || c.StartMs > total || c.DurationMs < 50 || c.DurationMs > total-c.StartMs || c.OffsetMs < 0 || c.OffsetMs > 3600000 || c.FadeInMs < 0 || c.FadeInMs > c.DurationMs || c.FadeOutMs < 0 || c.FadeOutMs > c.DurationMs || c.Volume < 0 || c.Volume > 200 {
			return Fail("invalid", "片段时间超出画面范围或音量无效")
		}
		ids[c.ID] = true
		if c.Asset != "" && !ValidAudioAsset(c.Asset) || utf8.RuneCountInString(c.Text) > 200 || len(c.Name) > 512 || len(c.Voice) > 200 || len(c.Speaker) > 128 || len(c.Rate) > 12 || len(c.Pitch) > 12 || len(c.Emotion) > 32 || !ValidInstruction(c.Instruction) {
			return Fail("invalid", "片段内容无效")
		}
		switch c.Kind {
		case "subtitle":
			if c.Asset != "" || c.Color != "" && !textColor.MatchString(c.Color) || c.Size != 0 && (c.Size < 18 || c.Size > 88) || (c.Position != "" && c.Position != "top" && c.Position != "middle" && c.Position != "bottom") || (c.Font != "" && c.Font != "bold" && c.Font != "regular") {
				return Fail("invalid", "字幕格式无效")
			}
		case "voice":
		case "bgm", "ambience", "effect":
			if c.Asset == "" && (c.Preset == "" || len(c.Preset) > 32 || strings.Trim(c.Preset, "abcdefghijklmnopqrstuvwxyz0123456789_-") != "" || c.Preset == "none") {
				return Fail("invalid", "请指定音频素材或有效预设")
			}
		default:
			return Fail("invalid", "未知轨道类型")
		}
	}
	return nil
}
