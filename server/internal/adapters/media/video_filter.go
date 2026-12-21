package media

import (
	"fmt"
	"math"
	"strings"
)

const (
	videoFPS             = 24
	defaultXfadeDuration = 0.35
)

// computeFadeDuration picks a safe crossfade duration that never exceeds a third of the shortest shot.
func computeFadeDuration(durations []float64) float64 {
	if len(durations) <= 1 {
		return 0
	}
	shortest := durations[0]
	for _, d := range durations[1:] {
		if d < shortest {
			shortest = d
		}
	}
	fade := math.Min(defaultXfadeDuration, shortest/3.0)
	return math.Round(fade*100) / 100
}

type audioMixLevels struct {
	bgmGain      float64
	ambienceGain float64
}

// buildVideoFilterComplex constructs a unified FFmpeg filter_complex graph with
// static scaled shots, crossfade transitions, optional ASS captions, and multi-track audio mix.
func buildVideoFilterComplex(durations []float64, fadeSec float64, assFilter string, cues []narrationCue, hasBGM, hasAmbience bool, totalDuration float64) string {
	return buildVideoFilterComplexWithLevels(durations, fadeSec, assFilter, cues, hasBGM, hasAmbience, totalDuration, audioMixLevels{bgmGain: 0.28, ambienceGain: 0.22})
}

func buildVideoFilterComplexWithLevels(durations []float64, fadeSec float64, assFilter string, cues []narrationCue, hasBGM, hasAmbience bool, totalDuration float64, levels audioMixLevels) string {
	var b strings.Builder

	for i, dur := range durations {
		frames := max(1, int(math.Round(dur*videoFPS)))
		fmt.Fprintf(
			&b,
			"[%d:v]scale=1280:720:force_original_aspect_ratio=decrease,pad=1280:720:(ow-iw)/2:(oh-ih)/2:black,setsar=1,loop=loop=%d:size=1:start=0,settb=AVTB,setpts=N/(%d*TB),fps=%d,format=yuv420p[s%d];",
			i, frames-1, videoFPS, videoFPS, i,
		)
	}

	currentLabel := "s0"
	if len(durations) > 1 && fadeSec > 0 {
		elapsed := durations[0]
		for i := 1; i < len(durations); i++ {
			offset := math.Max(0, elapsed-fadeSec)
			nextLabel := fmt.Sprintf("x%d", i)
			fmt.Fprintf(
				&b,
				"[%s][s%d]xfade=transition=fade:duration=%.2f:offset=%.2f[%s];",
				currentLabel, i, fadeSec, offset, nextLabel,
			)
			currentLabel = nextLabel
			elapsed = offset + durations[i]
		}
	} else if len(durations) > 1 {
		for i := range durations {
			fmt.Fprintf(&b, "[s%d]", i)
		}
		fmt.Fprintf(&b, "concat=n=%d:v=1:a=0[vcat];", len(durations))
		currentLabel = "vcat"
	}

	if assFilter != "" {
		fmt.Fprintf(&b, "[%s]%s,format=yuv420p[vout]", currentLabel, assFilter)
	} else {
		fmt.Fprintf(&b, "[%s]format=yuv420p[vout]", currentLabel)
	}

	if len(cues) > 0 || hasBGM || hasAmbience {
		b.WriteByte(';')
		audioIdx := len(durations)
		fadeStart := math.Max(0, totalDuration-2.0)
		var mixInputs []string

		if len(cues) > 0 {
			for index, cue := range cues {
				vol := cue.Volume
				if vol <= 0 {
					vol = 1.5
				}
				fmt.Fprintf(&b, "[%d:a]adelay=%d:all=1,volume=%g[v%d];", audioIdx+index, int(cue.Delay*1000+0.5), vol, index)
			}
			for index := range cues {
				fmt.Fprintf(&b, "[v%d]", index)
			}
			fmt.Fprintf(&b, "amix=inputs=%d:duration=longest:normalize=0[voice];", len(cues))
			audioIdx += len(cues)
			mixInputs = append(mixInputs, "[voice]")
		}
		if hasBGM {
			bgmGain := levels.bgmGain
			if bgmGain <= 0 {
				bgmGain = 0.28
			}
			fmt.Fprintf(&b, "[%d:a]volume=%.2f,afade=t=out:st=%.2f:d=2[bg];", audioIdx, bgmGain, fadeStart)
			audioIdx++
			mixInputs = append(mixInputs, "[bg]")
		}
		if hasAmbience {
			ambGain := levels.ambienceGain
			if ambGain <= 0 {
				ambGain = 0.22
			}
			fmt.Fprintf(&b, "[%d:a]volume=%.2f,afade=t=in:st=0:d=0.6,afade=t=out:st=%.2f:d=1.5[amb];", audioIdx, ambGain, fadeStart)
			mixInputs = append(mixInputs, "[amb]")
		}

		if len(mixInputs) == 1 {
			fmt.Fprintf(&b, "%salimiter=limit=0.95[a]", mixInputs[0])
		} else {
			for _, label := range mixInputs {
				b.WriteString(label)
			}
			fmt.Fprintf(&b, "amix=inputs=%d:duration=longest:normalize=0,alimiter=limit=0.95[a]", len(mixInputs))
		}
	}

	return b.String()
}
