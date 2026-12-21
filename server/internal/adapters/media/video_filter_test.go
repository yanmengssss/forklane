package media

import (
	"math"
	"strings"
	"testing"
)

func TestAlignNarrationTimelineExtendsLongSpeechAndTrimsExcessSilence(t *testing.T) {
	pending := []spokenCue{
		{frame: 0, text: "很长的旁白台词", media: "narration-00.mp3", start: 0.1, end: 5.2},
		{frame: 1, text: "短句", media: "narration-01.mp3", start: 0.1, end: 1.1},
	}
	cues, timed, fade, total := alignNarrationTimeline(pending, []int{3, 9}, defaultXfadeDuration)
	if len(cues) != 2 {
		t.Fatalf("expected 2 narration cues, got %d", len(cues))
	}
	if fade != defaultXfadeDuration {
		t.Fatalf("expected fade %.2f, got %.2f", defaultXfadeDuration, fade)
	}
	// Frame 0 had 5.2s speech against 3s authored -> must extend past 5.2s + buffers.
	if timed[0] < 6.0 {
		t.Fatalf("expected frame 0 to extend for 5.2s speech, got %.2f", timed[0])
	}
	// Frame 1 had 1.1s speech against 9s authored -> must trim dead silence well below 9s.
	if timed[1] >= 5.0 {
		t.Fatalf("expected frame 1 to trim excessive dead silence, got %.2f", timed[1])
	}
	// Second cue must start after frame 0 transitions into frame 1.
	expectedFrame1Start := timed[0] - fade
	if cues[1].Delay < expectedFrame1Start+0.14 {
		t.Fatalf("expected frame 1 cue delay >= %.2f, got %.2f", expectedFrame1Start+0.14, cues[1].Delay)
	}
	expectedTotal := math.Round((timed[0]+timed[1]-fade)*100) / 100
	if math.Abs(total-expectedTotal) > 0.02 {
		t.Fatalf("expected total %.2f, got %.2f", expectedTotal, total)
	}
}

func TestAlignNarrationTimelinePreservesShortRequestedDuration(t *testing.T) {
	pending := []spokenCue{
		{frame: 0, text: "暴雨压城", media: "narration-00.mp3", start: 0.1, end: 1.0},
		{frame: 1, text: "码头救援", media: "narration-01.mp3", start: 0.1, end: 1.0},
	}
	_, _, _, total := alignNarrationTimeline(pending, []int{2, 3}, defaultXfadeDuration)
	if total < 4.95 || total > 5.5 {
		t.Fatalf("expected total near 5.0s for [2,3] authored with 1s speech, got %.2f", total)
	}
}

func TestBuildVideoFilterComplexIncludesStaticShotsXfadeAndAudioIndices(t *testing.T) {
	cues := []narrationCue{
		{Text: "第一镜", File: "narration-00.mp3", Delay: 0.1, Start: 0.2, End: 1.4},
		{Text: "第二镜", File: "narration-01.mp3", Delay: 2.5, Start: 2.6, End: 3.8},
	}
	filter := buildVideoFilterComplex([]float64{2.35, 3.0}, 0.35, "ass=captions.ass:fontsdir=.", cues, true, true, 5.0)
	if strings.Contains(filter, "zoompan") {
		t.Fatalf("expected filter_complex to omit zoompan camera motion, got:\n%s", filter)
	}
	for _, want := range []string{
		"[0:v]scale=1280:720:force_original_aspect_ratio=decrease,pad=1280:720:(ow-iw)/2:(oh-ih)/2:black,setsar=1,loop=loop=55:size=1:start=0,settb=AVTB,setpts=N/(24*TB),fps=24,format=yuv420p[s0]",
		"[1:v]scale=1280:720:force_original_aspect_ratio=decrease,pad=1280:720:(ow-iw)/2:(oh-ih)/2:black,setsar=1,loop=loop=71:size=1:start=0,settb=AVTB,setpts=N/(24*TB),fps=24,format=yuv420p[s1]",
		"[s0][s1]xfade=transition=fade:duration=0.35:offset=2.00[x1]",
		"[x1]ass=captions.ass:fontsdir=.,format=yuv420p[vout]",
		"[2:a]adelay=100:all=1,volume=1.5[v0]",
		"[3:a]adelay=2500:all=1,volume=1.5[v1]",
		"[4:a]volume=0.28,afade=t=out:st=3.00:d=2[bg]",
		"[5:a]volume=0.22,afade=t=in:st=0:d=0.6,afade=t=out:st=3.00:d=1.5[amb]",
		"[voice][bg][amb]amix=inputs=3:duration=longest:normalize=0,alimiter=limit=0.95[a]",
	} {
		if !strings.Contains(filter, want) {
			t.Fatalf("expected filter_complex to contain %q, got:\n%s", want, filter)
		}
	}
}

func TestBuildVideoFilterComplexSingleShotNoXfade(t *testing.T) {
	filter := buildVideoFilterComplex([]float64{4.0}, 0, "", nil, false, false, 4.0)
	if strings.Contains(filter, "xfade") {
		t.Fatalf("single shot should not contain xfade: %s", filter)
	}
	if !strings.Contains(filter, "[s0]format=yuv420p[vout]") {
		t.Fatalf("expected direct [vout] mapping, got: %s", filter)
	}
}
