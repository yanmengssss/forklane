package media

import (
	"os"
	"path/filepath"
	"testing"

	d "server-greate/internal/domain/runtime"
)

func TestSplitSpeakerCaptionSwitchesVoiceAndStripsSpeakerPrefix(t *testing.T) {
	audio := &d.VideoAudio{
		NarratorVoice: "yunxi",
		CharacterVoices: map[string]string{
			"林夏": "xiaoxiao",
			"陈默": "yunjian",
		},
	}
	display, spoken, voice := splitSpeakerCaption("林夏：别回头，往码头跑。", audio)
	if display != "林夏：别回头，往码头跑。" || spoken != "别回头，往码头跑。" || voice != "zh-CN-XiaoxiaoNeural" {
		t.Fatalf("unexpected speaker split: display=%q spoken=%q voice=%q", display, spoken, voice)
	}
	display2, spoken2, voice2 := splitSpeakerCaption("雨越下越大。", audio)
	if display2 != "雨越下越大。" || spoken2 != "雨越下越大。" || voice2 != "zh-CN-YunxiNeural" {
		t.Fatalf("unexpected narrator split: display=%q spoken=%q voice=%q", display2, spoken2, voice2)
	}
}

func TestMoodScoreAndAmbienceSynthesizeValidWAV(t *testing.T) {
	dir := t.TempDir()
	for _, mood := range []string{"calm", "tense", "sad", "mystery"} {
		path := filepath.Join(dir, mood+".wav")
		if err := writeMoodScore(path, mood, 2); err != nil {
			t.Fatalf("writeMoodScore(%s): %v", mood, err)
		}
		info, err := os.Stat(path)
		if err != nil || info.Size() < 44+24000*2 {
			t.Fatalf("mood wav %s invalid: %v", mood, err)
		}
	}
	for _, amb := range []string{"rain", "wind", "city", "night", "cafe"} {
		path := filepath.Join(dir, amb+".wav")
		if err := writeAmbience(path, amb, 2); err != nil {
			t.Fatalf("writeAmbience(%s): %v", amb, err)
		}
		info, err := os.Stat(path)
		if err != nil || info.Size() < 44+24000*2 {
			t.Fatalf("ambience wav %s invalid: %v", amb, err)
		}
	}
}

func TestSanitizeRatePitchAndResolveFrameSpeech(t *testing.T) {
	if got := sanitizeRate("+20%"); got != "+20%" {
		t.Fatalf("sanitizeRate(+20%%) = %q", got)
	}
	if got := sanitizeRate("-80%"); got != "-50%" {
		t.Fatalf("sanitizeRate(-80%%) = %q", got)
	}
	if got := sanitizeRate("0%"); got != "" {
		t.Fatalf("sanitizeRate(0%%) = %q", got)
	}
	if got := sanitizePitch("+8Hz"); got != "+8Hz" {
		t.Fatalf("sanitizePitch(+8Hz) = %q", got)
	}
	if got := sanitizePitch("-99Hz"); got != "-50Hz" {
		t.Fatalf("sanitizePitch(-99Hz) = %q", got)
	}

	frame := &d.VideoFrame{Speaker: "老板", Voice: "yunjian"}
	display, spoken, speaker, voice := resolveFrameSpeech("老板：方案今晚交给我。", frame, &d.VideoAudio{NarratorVoice: "yunxi"})
	if display != "老板：方案今晚交给我。" || spoken != "方案今晚交给我。" || speaker != "老板" || voice != "zh-CN-YunjianNeural" {
		t.Fatalf("unexpected resolveFrameSpeech: display=%q spoken=%q speaker=%q voice=%q", display, spoken, speaker, voice)
	}
	if speakerASSColor("老板") == "" {
		t.Fatalf("expected non-empty ASS color for named speaker")
	}
	if speakerASSColor("") != "" || speakerASSColor("旁白") != "" {
		t.Fatalf("expected empty ASS color for narrator")
	}
}

func TestAudioPreviewerSynthesizeTrack(t *testing.T) {
	previewer := NewAudioPreviewer()
	data, contentType, err := previewer.SynthesizeTrack(t.Context(), "bgm", "tense", 4)
	if err != nil || contentType != "audio/wav" || len(data) < 44+24000*2 {
		t.Fatalf("unexpected track preview result: ct=%q len=%d err=%v", contentType, len(data), err)
	}
}
