package media

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	d "server-greate/internal/domain/runtime"
)

type narrationCue struct {
	Text         string
	Speaker      string
	File         string
	Start        float64
	End          float64
	Delay        float64
	Volume       float64
	HideSubtitle bool
	Style        string
}

// renderNarration synthesizes each visible subtitle separately and aligns shot durations to actual TTS speech.
func renderNarration(ctx context.Context, work string, captions []string, durations []int) ([]narrationCue, []float64, float64, float64, error) {
	return renderNarrationWithAudio(ctx, work, captions, durations, nil)
}

// renderNarrationWithAudio synthesizes narration using optional narrator and per-character voice presets.
func renderNarrationWithAudio(ctx context.Context, work string, captions []string, durations []int, audio *d.VideoAudio) ([]narrationCue, []float64, float64, float64, error) {
	return renderNarrationWithFrames(ctx, work, captions, durations, nil, audio, nil)
}

// renderNarrationWithFrames synthesizes per-shot narration using optional per-frame voice, rate, pitch, and pause overrides.
func renderNarrationWithFrames(ctx context.Context, work string, captions []string, durations []int, frames []d.VideoFrame, audio *d.VideoAudio, bailian *Bailian) ([]narrationCue, []float64, float64, float64, error) {
	baseDurations := make([]float64, len(durations))
	for i, dur := range durations {
		baseDurations[i] = float64(dur)
	}
	if len(captions) == 0 {
		fade := computeFadeDuration(baseDurations)
		adjusted, total := compensateFadeDurations(baseDurations, fade)
		return nil, adjusted, fade, total, nil
	}
	hasSpeech := false
	for _, caption := range captions {
		hasSpeech = hasSpeech || safeSubtitle(caption) != ""
	}
	if !hasSpeech {
		fade := computeFadeDuration(baseDurations)
		adjusted, total := compensateFadeDurations(baseDurations, fade)
		return nil, adjusted, fade, total, nil
	}
	commandName := os.Getenv("FORKLANE_EDGE_TTS")
	if commandName == "" {
		commandName = "edge-tts"
	}
	pending, err := synthesizeCuesWithFrames(ctx, commandName, work, captions, frames, audio, bailian)
	if err != nil {
		return nil, nil, 0, 0, err
	}
	cues, timed, fade, total := alignNarrationTimeline(pending, durations, defaultXfadeDuration)
	return cues, timed, fade, total, nil
}

// compensateFadeDurations preserves requested non-fading hold times when crossfades overlap adjacent shots.
func compensateFadeDurations(durations []float64, fade float64) ([]float64, float64) {
	adjusted := append([]float64(nil), durations...)
	if len(adjusted) == 0 {
		return adjusted, 0
	}
	total := 0.0
	for i := range adjusted {
		if i < len(adjusted)-1 && fade > 0 {
			adjusted[i] = math.Round((adjusted[i]+fade)*100) / 100
		}
		total += adjusted[i]
	}
	if len(adjusted) > 1 && fade > 0 {
		total -= float64(len(adjusted)-1) * fade
	}
	return adjusted, math.Round(total*100) / 100
}

// alignNarrationTimeline drives each spoken frame's duration from actual TTS audio length,
// trimming excessive dead silence while keeping xfade transitions and subtitles in sync.
func alignNarrationTimeline(pending []spokenCue, durations []int, targetFade float64) ([]narrationCue, []float64, float64, float64) {
	fade := 0.0
	if len(durations) > 1 && targetFade > 0 {
		fade = targetFade
	}
	timed := make([]float64, len(durations))
	frameSpeech := make([]float64, len(durations))
	for _, cue := range pending {
		if cue.frame >= 0 && cue.frame < len(durations) {
			frameSpeech[cue.frame] += cue.end + 0.18 + cue.pauseAfter
		}
	}
	for frame, authored := range durations {
		authoredSec := float64(authored)
		speech := frameSpeech[frame]
		if speech > 0 {
			leadIn := 0.10
			if frame > 0 && fade > 0 {
				leadIn = 0.15
			}
			tail := 0.35
			if frame < len(durations)-1 && fade > 0 {
				tail += fade
			}
			natural := math.Max(1.6, leadIn+speech+tail)
			// Keep authored pacing when it is close to natural speech, but trim >1.5s of dead silence.
			maxSilenceBound := natural + 1.5
			target := authoredSec
			if frame < len(durations)-1 && fade > 0 {
				target += fade
			}
			if target < natural {
				target = natural
			} else if target > maxSilenceBound {
				target = maxSilenceBound
			}
			timed[frame] = math.Round(target*100) / 100
		} else {
			if frame < len(durations)-1 && fade > 0 {
				authoredSec += fade
			}
			timed[frame] = math.Round(authoredSec*100) / 100
		}
	}
	fade = computeFadeDuration(timed)

	cues := make([]narrationCue, 0, len(pending))
	frameStart := 0.0
	cursor := 0
	for frame := range durations {
		leadIn := 0.10
		if frame > 0 && fade > 0 {
			leadIn = 0.15
		}
		segmentStart := leadIn
		for cursor < len(pending) && pending[cursor].frame == frame {
			cue := pending[cursor]
			cues = append(cues, narrationCue{
				Text:         cue.text,
				Speaker:      cue.speaker,
				File:         cue.media,
				Delay:        frameStart + segmentStart,
				Start:        frameStart + segmentStart + cue.start,
				End:          frameStart + segmentStart + cue.end,
				Volume:       cue.volume,
				HideSubtitle: cue.hideSubtitle,
			})
			segmentStart += cue.end + 0.18 + cue.pauseAfter
			cursor++
		}
		if frame < len(durations)-1 {
			frameStart += timed[frame] - fade
		} else {
			frameStart += timed[frame]
		}
	}
	return cues, timed, fade, math.Round(frameStart*100) / 100
}

// spokenCue is one synthesized sentence before it is placed on the timeline.
type spokenCue struct {
	frame        int
	text         string
	spoken       string
	speaker      string
	voice        string
	rate         string
	pitch        string
	pauseAfter   float64
	volume       float64
	hideSubtitle bool
	media        string
	start, end   float64
}

// synthesizeCuesWithFrames synthesizes every sentence with bounded parallelism and per-frame voice/rate/pitch controls.
func synthesizeCuesWithFrames(ctx context.Context, commandName, work string, captions []string, frames []d.VideoFrame, audio *d.VideoAudio, bailian *Bailian) ([]spokenCue, error) {
	var pending []spokenCue
	for frame, caption := range captions {
		var frameMeta *d.VideoFrame
		if frame < len(frames) {
			frameMeta = &frames[frame]
		}
		display, spoken, speaker, voiceID := resolveFrameSpeech(caption, frameMeta, audio)
		if spoken == "" {
			continue
		}
		rate, pitch := "", ""
		pauseAfter := 0.0
		volume := 1.5
		hideSub := false
		if frameMeta != nil {
			rate = sanitizeRate(frameMeta.Rate)
			pitch = sanitizePitch(frameMeta.Pitch)
			if frameMeta.PauseAfterMs > 0 {
				pauseAfter = float64(frameMeta.PauseAfterMs) / 1000.0
			}
			if frameMeta.Volume > 0 {
				volume = float64(frameMeta.Volume) / 100.0
			}
			hideSub = frameMeta.HideSubtitle
		}
		displaySegs := subtitleSegments(display)
		spokenSegs := subtitleSegments(spoken)
		if strings.HasPrefix(voiceID, "cosyvoice") {
			if d.CosyModel(voiceID) == "" || bailian == nil {
				return nil, errors.New("请检查 CosyVoice 3.5 音色和服务端密钥")
			}
			displaySegs, spokenSegs = []string{display}, []string{spoken}
		} else if _, err := exec.LookPath(commandName); err != nil {
			return nil, errors.New("Edge TTS 未安装，无法生成有声视频")
		}
		for idx, segment := range spokenSegs {
			name := fmt.Sprintf("narration-%02d.mp3", len(pending))
			visible := segment
			if len(displaySegs) == len(spokenSegs) {
				visible = displaySegs[idx]
			} else if idx == 0 && display != spoken {
				prefixEnd := strings.IndexAny(display, "：:")
				if prefixEnd > 0 {
					sepLen := 1
					if display[prefixEnd] != ':' {
						sepLen = len("：")
					}
					visible = display[:prefixEnd+sepLen] + segment
				}
			}
			segPause := 0.0
			if idx == len(spokenSegs)-1 {
				segPause = pauseAfter
			}
			pending = append(pending, spokenCue{
				frame:        frame,
				text:         visible,
				spoken:       segment,
				speaker:      speaker,
				voice:        voiceID,
				rate:         rate,
				pitch:        pitch,
				pauseAfter:   segPause,
				volume:       volume,
				hideSubtitle: hideSub,
				media:        name,
			})
		}
	}
	limit := ttsConcurrency()
	sem := make(chan struct{}, limit)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var firstErr error
	for index := range pending {
		wg.Add(1)
		go func(cue *spokenCue, name string, subtitleName string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			if d.CosyModel(cue.voice) != "" {
				data, _, seconds, err := bailian.speech(ctx, cue.spoken, cue.voice, cue.rate, cue.pitch, "")
				if err == nil {
					cue.media = strings.TrimSuffix(name, ".mp3") + ".wav"
					cue.end = seconds
					err = os.WriteFile(filepath.Join(work, cue.media), data, 0600)
				}
				if err != nil {
					mu.Lock()
					if firstErr == nil {
						firstErr = err
					}
					mu.Unlock()
				}
				return
			}
			if err := synthesizeCueWithOptions(ctx, commandName, work, cue.spoken, cue.voice, cue.rate, cue.pitch, name, subtitleName); err != nil {
				mu.Lock()
				if firstErr == nil {
					firstErr = err
				}
				mu.Unlock()
				return
			}
			file, err := os.Stat(filepath.Join(work, name))
			if err != nil || file.Size() < 1000 {
				mu.Lock()
				if firstErr == nil {
					firstErr = errors.New("Edge TTS 未返回有效配音")
				}
				mu.Unlock()
				return
			}
			subtitles, err := os.ReadFile(filepath.Join(work, subtitleName))
			if err != nil {
				mu.Lock()
				if firstErr == nil {
					firstErr = err
				}
				mu.Unlock()
				return
			}
			start, end, err := speechBounds(string(subtitles))
			if err != nil {
				mu.Lock()
				if firstErr == nil {
					firstErr = err
				}
				mu.Unlock()
				return
			}
			cue.start, cue.end = start, end
		}(&pending[index], fmt.Sprintf("narration-%02d.mp3", index), fmt.Sprintf("narration-%02d.srt", index))
	}
	wg.Wait()
	if firstErr != nil {
		return nil, firstErr
	}
	return pending, nil
}

// ttsConcurrency keeps parallel Edge TTS requests high enough to hide latency but low
// enough that the service does not start rejecting them.
func ttsConcurrency() int {
	value, err := strconv.Atoi(os.Getenv("FORKLANE_TTS_CONCURRENCY"))
	if err != nil || value < 1 {
		return 3
	}
	return min(value, 8)
}

// synthesizeCueWithOptions retries temporary TTS transport failures with optional rate and pitch flags.
func synthesizeCueWithOptions(ctx context.Context, commandName, work, segment, voiceID, rate, pitch, mediaName, subtitleName string) error {
	voice := resolveVoiceID(voiceID)
	args := []string{"--text", segment, "--voice", voice}
	if safeRate := sanitizeRate(rate); safeRate != "" {
		args = append(args, "--rate="+safeRate)
	}
	if safePitch := sanitizePitch(pitch); safePitch != "" {
		args = append(args, "--pitch="+safePitch)
	}
	args = append(args, "--write-media", mediaName, "--write-subtitles", subtitleName, "--no-progress")
	var last error
	for attempt := 0; attempt < 3; attempt++ {
		_ = os.Remove(filepath.Join(work, mediaName))
		_ = os.Remove(filepath.Join(work, subtitleName))
		command := exec.CommandContext(ctx, commandName, args...)
		command.Dir = work
		detail, err := command.CombinedOutput()
		if err == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if len(detail) > 700 {
			detail = detail[len(detail)-700:]
		}
		last = fmt.Errorf("Edge TTS 配音失败: %w: %s", err, detail)
		if attempt < 2 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(attempt+1) * time.Second):
			}
		}
	}
	return last
}

// speechBounds reads the first and last speech timestamps emitted by Edge TTS.
func speechBounds(subtitles string) (float64, float64, error) {
	start, end := -1.0, -1.0
	for _, line := range strings.Split(subtitles, "\n") {
		left, right, ok := strings.Cut(strings.TrimSpace(line), " --> ")
		if !ok {
			continue
		}
		first, err := speechTime(left)
		if err != nil {
			return 0, 0, err
		}
		last, err := speechTime(right)
		if err != nil {
			return 0, 0, err
		}
		if start < 0 {
			start = first
		}
		end = last
	}
	if start < 0 || end <= start {
		return 0, 0, errors.New("Edge TTS 未返回有效的语音时间")
	}
	return start, end, nil
}

// speechTime converts an SRT timestamp into seconds.
func speechTime(value string) (float64, error) {
	var hours, minutes, seconds, milliseconds int
	if _, err := fmt.Sscanf(value, "%d:%d:%d,%d", &hours, &minutes, &seconds, &milliseconds); err != nil {
		return 0, errors.New("Edge TTS 返回了无效的语音时间")
	}
	return float64(hours*3600+minutes*60+seconds) + float64(milliseconds)/1000, nil
}

// writeScore synthesizes a quiet repeating music bed for one scene.
func writeScore(path string, seconds int) error {
	const rate = 24000
	if seconds < 1 || seconds > 300 {
		return errors.New("invalid score duration")
	}
	dataBytes := uint32(rate * seconds * 2)
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()
	header := make([]byte, 44)
	copy(header[0:], "RIFF")
	binary.LittleEndian.PutUint32(header[4:], 36+dataBytes)
	copy(header[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(header[16:], 16)
	binary.LittleEndian.PutUint16(header[20:], 1)
	binary.LittleEndian.PutUint16(header[22:], 1)
	binary.LittleEndian.PutUint32(header[24:], rate)
	binary.LittleEndian.PutUint32(header[28:], rate*2)
	binary.LittleEndian.PutUint16(header[32:], 2)
	binary.LittleEndian.PutUint16(header[34:], 16)
	copy(header[36:], "data")
	binary.LittleEndian.PutUint32(header[40:], dataBytes)
	if _, err = file.Write(header); err != nil {
		return err
	}
	chords := [4][3]int{{57, 60, 64}, {53, 57, 60}, {48, 52, 55}, {55, 59, 62}}
	buffer := make([]byte, rate*2)
	for beat := 0; beat < seconds; beat++ {
		note := chords[(beat/6)%4][beat%3]
		if beat%2 == 1 {
			note += 12
		}
		frequency := 440 * math.Pow(2, float64(note-69)/12)
		for sample := 0; sample < rate; sample++ {
			t := float64(sample) / rate
			value := (math.Sin(2*math.Pi*frequency*t) + .22*math.Sin(4*math.Pi*frequency*t)) * math.Exp(-2*t) * math.Min(t*60, 1) * .06
			binary.LittleEndian.PutUint16(buffer[sample*2:], uint16(int16(value*32767)))
		}
		if _, err = file.Write(buffer); err != nil {
			return err
		}
	}
	return nil
}
