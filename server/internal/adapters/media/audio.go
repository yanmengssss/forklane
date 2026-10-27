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
	"strings"
	"time"
)

type narrationCue struct {
	Text  string
	File  string
	Start float64
	End   float64
	Delay float64
}

// renderNarration synthesizes each visible subtitle separately and places its speech on the video timeline.
func renderNarration(ctx context.Context, work string, captions []string, durations []int) ([]narrationCue, []int, error) {
	adjusted := append([]int(nil), durations...)
	if len(captions) == 0 {
		return nil, adjusted, nil
	}
	hasSpeech := false
	for _, caption := range captions {
		hasSpeech = hasSpeech || safeSubtitle(caption) != ""
	}
	if !hasSpeech {
		return nil, adjusted, nil
	}
	commandName := os.Getenv("FORKLANE_EDGE_TTS")
	if commandName == "" {
		commandName = "edge-tts"
	}
	if _, err := exec.LookPath(commandName); err != nil {
		return nil, nil, errors.New("Edge TTS 未安装，无法生成有声视频")
	}
	cues := make([]narrationCue, 0, len(captions))
	frameStart := 0.0
	for frame, caption := range captions {
		segmentStart := 0.0
		for _, segment := range subtitleSegments(safeSubtitle(caption)) {
			index := len(cues)
			name := fmt.Sprintf("narration-%02d", index)
			mediaName, subtitleName := name+".mp3", name+".srt"
			if err := synthesizeCue(ctx, commandName, work, segment, mediaName, subtitleName); err != nil {
				return nil, nil, err
			}
			if file, err := os.Stat(filepath.Join(work, mediaName)); err != nil || file.Size() < 1000 {
				return nil, nil, errors.New("Edge TTS 未返回有效配音")
			}
			subtitles, err := os.ReadFile(filepath.Join(work, subtitleName))
			if err != nil {
				return nil, nil, err
			}
			spokenStart, spokenEnd, err := speechBounds(string(subtitles))
			if err != nil {
				return nil, nil, err
			}
			cues = append(cues, narrationCue{Text: segment, File: mediaName, Delay: frameStart + segmentStart, Start: frameStart + segmentStart + spokenStart, End: frameStart + segmentStart + spokenEnd})
			segmentStart += spokenEnd + 0.2
		}
		adjusted[frame] = max(adjusted[frame], int(math.Ceil(segmentStart+0.2)))
		frameStart += float64(adjusted[frame])
	}
	return cues, adjusted, nil
}

// synthesizeCue retries temporary TTS transport failures before abandoning a video render.
func synthesizeCue(ctx context.Context, commandName, work, segment, mediaName, subtitleName string) error {
	var last error
	for attempt := 0; attempt < 3; attempt++ {
		_ = os.Remove(filepath.Join(work, mediaName))
		_ = os.Remove(filepath.Join(work, subtitleName))
		command := exec.CommandContext(ctx, commandName, "--text", segment, "--voice", "zh-CN-YunxiNeural", "--write-media", mediaName, "--write-subtitles", subtitleName, "--no-progress")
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
