package media

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	d "server-greate/internal/domain/runtime"
)

const defaultNarratorVoiceID = "zh-CN-YunxiNeural"

var voicePresetMap = map[string]string{
	"yunxi":    "zh-CN-YunxiNeural",
	"xiaoxiao": "zh-CN-XiaoxiaoNeural",
	"xiaoyi":   "zh-CN-XiaoyiNeural",
	"yunjian":  "zh-CN-YunjianNeural",
	"yunyang":  "zh-CN-YunyangNeural",
}

// resolveVoiceID maps a short preset key or full Edge TTS voice identifier to a safe voice name.
func resolveVoiceID(value string) string {
	trimmed := strings.TrimSpace(value)
	if strings.HasPrefix(trimmed, "cosyvoice") {
		return trimmed
	}
	if trimmed == "" {
		return defaultNarratorVoiceID
	}
	if mapped, ok := voicePresetMap[strings.ToLower(trimmed)]; ok {
		return mapped
	}
	if strings.HasPrefix(trimmed, "zh-") && strings.HasSuffix(trimmed, "Neural") && !strings.ContainsAny(trimmed, " \t\r\n/\\;") {
		return trimmed
	}
	return defaultNarratorVoiceID
}

// splitSpeakerCaption detects a leading "Speaker: dialogue" prefix so TTS switches voice without reading the name aloud.
func splitSpeakerCaption(caption string, audio *d.VideoAudio) (displayText, spokenText, voiceID string) {
	cleaned := safeSubtitle(caption)
	defaultVoice := defaultNarratorVoiceID
	if audio != nil {
		defaultVoice = resolveVoiceID(audio.NarratorVoice)
	}
	if cleaned == "" || audio == nil || len(audio.CharacterVoices) == 0 {
		return cleaned, cleaned, defaultVoice
	}
	sepIdx := -1
	sepLen := 0
	for i, r := range cleaned {
		if r == '：' || r == ':' {
			sepIdx = i
			sepLen = utf8.RuneLen(r)
			break
		}
	}
	if sepIdx <= 0 {
		return cleaned, cleaned, defaultVoice
	}
	speaker := strings.TrimSpace(cleaned[:sepIdx])
	rest := strings.TrimSpace(cleaned[sepIdx+sepLen:])
	if speaker == "" || rest == "" || utf8.RuneCountInString(speaker) > 12 {
		return cleaned, cleaned, defaultVoice
	}
	for name, voice := range audio.CharacterVoices {
		if strings.EqualFold(strings.TrimSpace(name), speaker) && strings.TrimSpace(voice) != "" {
			return cleaned, rest, resolveVoiceID(voice)
		}
	}
	return cleaned, cleaned, defaultVoice
}

// sanitizeRate validates an Edge TTS rate string like "+15%" or "-10%" clamped to [-50%, +100%].
func sanitizeRate(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	trimmed = strings.TrimSuffix(trimmed, "%")
	val, err := strconv.Atoi(trimmed)
	if err != nil || val == 0 {
		return ""
	}
	if val < -50 {
		val = -50
	} else if val > 100 {
		val = 100
	}
	if val > 0 {
		return fmt.Sprintf("+%d%%", val)
	}
	return fmt.Sprintf("%d%%", val)
}

// sanitizePitch validates an Edge TTS pitch string like "+5Hz" or "-5Hz" clamped to [-50Hz, +50Hz].
func sanitizePitch(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	trimmed = strings.TrimSuffix(strings.TrimSuffix(trimmed, "Hz"), "hz")
	val, err := strconv.Atoi(trimmed)
	if err != nil || val == 0 {
		return ""
	}
	if val < -50 {
		val = -50
	} else if val > 50 {
		val = 50
	}
	if val > 0 {
		return fmt.Sprintf("+%dHz", val)
	}
	return fmt.Sprintf("%dHz", val)
}

// resolveFrameSpeech resolves display text, spoken text, speaker label, and voice ID for one timeline frame.
func resolveFrameSpeech(caption string, frame *d.VideoFrame, audio *d.VideoAudio) (displayText, spokenText, speaker, voiceID string) {
	cleaned := safeSubtitle(caption)
	defaultVoice := defaultNarratorVoiceID
	if audio != nil {
		defaultVoice = resolveVoiceID(audio.NarratorVoice)
	}
	if cleaned == "" {
		return "", "", "", defaultVoice
	}
	// Detect optional "Speaker: dialogue" prefix.
	prefixSpeaker, prefixRest := "", ""
	for i, r := range cleaned {
		if r == '：' || r == ':' {
			s := strings.TrimSpace(cleaned[:i])
			rest := strings.TrimSpace(cleaned[i+utf8.RuneLen(r):])
			if s != "" && rest != "" && utf8.RuneCountInString(s) <= 12 {
				prefixSpeaker = s
				prefixRest = rest
			}
			break
		}
	}
	if frame != nil && strings.TrimSpace(frame.Speaker) != "" {
		speaker = strings.TrimSpace(frame.Speaker)
	} else {
		speaker = prefixSpeaker
	}
	spokenText = cleaned
	if prefixRest != "" && (speaker != "" || (frame != nil && strings.TrimSpace(frame.Voice) != "")) {
		spokenText = prefixRest
	}
	displayText = cleaned
	if frame != nil && strings.TrimSpace(frame.Voice) != "" {
		return displayText, spokenText, speaker, resolveVoiceID(frame.Voice)
	}
	if speaker != "" && audio != nil {
		for name, voice := range audio.CharacterVoices {
			if strings.EqualFold(strings.TrimSpace(name), speaker) && strings.TrimSpace(voice) != "" {
				return displayText, spokenText, speaker, resolveVoiceID(voice)
			}
		}
	}
	return displayText, spokenText, speaker, defaultVoice
}

// speakerASSColor returns a readable ASS BGR color override for distinct speakers, or empty for narrator.
func speakerASSColor(speaker string) string {
	trimmed := strings.TrimSpace(speaker)
	if trimmed == "" || trimmed == "旁白" {
		return ""
	}
	palette := []string{
		"&H0082E0FF&", // warm gold (#FFE082)
		"&H00EADE80&", // sky cyan (#80DEEA)
		"&H0091ABFF&", // soft coral (#FFAB91)
		"&H00A7D6A5&", // soft mint (#A5D6A7)
		"&H00D893CE&", // soft lavender (#CE93D8)
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(trimmed))
	return palette[int(h.Sum32()%uint32(len(palette)))]
}

type AudioPresets struct {
	Files *Files
	Keys  map[string]string
}

// prepareOptionalAudioTrack stages a configured OSS preset or synthesizes the selected built-in sound.
func (a AudioPresets) prepareOptionalAudioTrack(ctx context.Context, work, category, preset, targetBase string, seconds int, fallback func(string, string, int) error) (string, bool, error) {
	key := sanitizeAudioKey(preset)
	if key == "" || key == "none" {
		return "", false, nil
	}
	if custom := a.Keys[category+"/"+key]; custom != "" {
		ext := strings.ToLower(filepath.Ext(custom))
		destName := targetBase + ext
		if err := a.stage(ctx, custom, filepath.Join(work, destName)); err != nil {
			return "", false, err
		}
		return destName, true, nil
	}
	destName := targetBase + ".wav"
	if err := fallback(filepath.Join(work, destName), key, seconds); err != nil {
		return "", false, err
	}
	return destName, false, nil
}

func sanitizeAudioKey(raw string) string {
	key := strings.ToLower(strings.TrimSpace(raw))
	if key == "" || len(key) > 32 {
		return ""
	}
	for _, r := range key {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return ""
		}
	}
	return key
}

// stage copies a bounded registered audio object into the active renderer's temporary directory.
func (a AudioPresets) stage(ctx context.Context, key, destination string) error {
	if a.Files == nil {
		return errors.New("missing OSS audio reader")
	}
	in, err := a.Files.open(ctx, key)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(destination)
	if err != nil {
		return err
	}
	n, copyErr := io.Copy(out, io.LimitReader(in, (32<<20)+1))
	if err = errors.Join(copyErr, out.Close()); err != nil {
		return err
	}
	if n <= 0 || n > 32<<20 {
		return errors.New("invalid OSS audio size")
	}
	return nil
}

// writeMoodScore synthesizes a tailored harmonic music bed matching the selected scene mood.
func writeMoodScore(path, mood string, seconds int) error {
	const rate = 24000
	if seconds < 1 || seconds > 300 {
		return errors.New("invalid score duration")
	}
	type moodSpec struct {
		chords  [4][3]int
		beatDiv int
		decay   float64
		amp     float64
	}
	spec := moodSpec{
		chords:  [4][3]int{{57, 60, 64}, {53, 57, 60}, {48, 52, 55}, {55, 59, 62}},
		beatDiv: 6,
		decay:   1.8,
		amp:     0.14,
	}
	switch mood {
	case "tense":
		spec = moodSpec{
			chords:  [4][3]int{{45, 48, 51}, {45, 48, 52}, {44, 48, 51}, {43, 46, 50}},
			beatDiv: 3,
			decay:   2.8,
			amp:     0.16,
		}
	case "sad":
		spec = moodSpec{
			chords:  [4][3]int{{57, 60, 64}, {55, 59, 62}, {53, 57, 60}, {52, 55, 59}},
			beatDiv: 8,
			decay:   1.2,
			amp:     0.13,
		}
	case "mystery":
		spec = moodSpec{
			chords:  [4][3]int{{50, 55, 57}, {52, 57, 59}, {48, 53, 55}, {50, 56, 59}},
			beatDiv: 6,
			decay:   1.4,
			amp:     0.13,
		}
	}
	return writeMonoWAV(path, rate, seconds, func(second int, buffer []byte) {
		chord := spec.chords[(second/spec.beatDiv)%4]
		rootFreq := 440 * math.Pow(2, float64(chord[0]-69)/12)
		note := chord[second%3]
		if mood != "tense" && second%2 == 1 {
			note += 12
		}
		melodyFreq := 440 * math.Pow(2, float64(note-69)/12)
		for sample := 0; sample < rate; sample++ {
			t := float64(sample) / rate
			env := math.Sin(math.Pi*math.Min(1, t*8)) * math.Exp(-t*spec.decay)
			pad := 0.55 * math.Sin(2*math.Pi*rootFreq*t)
			lead := math.Sin(2*math.Pi*melodyFreq*t) + 0.25*math.Sin(4*math.Pi*melodyFreq*t)
			value := spec.amp * (pad*0.5 + lead*env)
			putPCM16(buffer, sample, value)
		}
	})
}

// writeAmbience synthesizes a subtle deterministic environmental bed (rain, wind, city, night, cafe).
func writeAmbience(path, ambience string, seconds int) error {
	const rate = 24000
	if seconds < 1 || seconds > 300 {
		return errors.New("invalid ambience duration")
	}
	var seed uint64 = 0x9e3779b97f4a7c15
	nextWhite := func() float64 {
		seed = seed*6364136223846793005 + 1442695040888963407
		return (float64((seed>>33)&0x7fffffff) / float64(0x3fffffff)) - 1.0
	}
	lp1, lp2 := 0.0, 0.0
	return writeMonoWAV(path, rate, seconds, func(second int, buffer []byte) {
		for sample := 0; sample < rate; sample++ {
			t := float64(second) + float64(sample)/rate
			w := nextWhite()
			var value float64
			switch ambience {
			case "rain":
				lp1 += 0.14 * (w - lp1)
				lp2 += 0.04 * (lp1 - lp2)
				patter := 0.0
				if w > 0.992 {
					patter = 0.25 * (w - 0.992) * 40
				}
				value = 0.18*(lp1*0.65+lp2*0.35) + patter
			case "wind":
				swell := 0.45 + 0.55*math.Sin(2*math.Pi*t*0.17)
				lp1 += (0.02 + 0.05*swell) * (w - lp1)
				lp2 += 0.02 * (lp1 - lp2)
				value = 0.24 * swell * lp2
			case "city":
				lp1 += 0.03 * (w - lp1)
				hum := 0.06 * math.Sin(2*math.Pi*62*t)
				value = 0.20*lp1 + hum
			case "night":
				lp1 += 0.02 * (w - lp1)
				pulse := math.Max(0, math.Sin(2*math.Pi*t*0.7))
				chirp := pulse * math.Max(0, math.Sin(2*math.Pi*t*14)) * math.Sin(2*math.Pi*3900*t)
				value = 0.08*lp1 + 0.035*chirp
			case "cafe":
				lp1 += 0.06 * (w - lp1)
				mod := 0.7 + 0.3*math.Sin(2*math.Pi*t*0.43)
				value = 0.15 * mod * lp1
			default:
				value = 0
			}
			putPCM16(buffer, sample, value)
		}
	})
}

func writeMonoWAV(path string, rate, seconds int, fillSecond func(second int, buffer []byte)) error {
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
	binary.LittleEndian.PutUint32(header[24:], uint32(rate))
	binary.LittleEndian.PutUint32(header[28:], uint32(rate*2))
	binary.LittleEndian.PutUint16(header[32:], 2)
	binary.LittleEndian.PutUint16(header[34:], 16)
	copy(header[36:], "data")
	binary.LittleEndian.PutUint32(header[40:], dataBytes)
	if _, err = file.Write(header); err != nil {
		return err
	}
	buffer := make([]byte, rate*2)
	for sec := 0; sec < seconds; sec++ {
		fillSecond(sec, buffer)
		if _, err = file.Write(buffer); err != nil {
			return err
		}
	}
	return nil
}

func putPCM16(buffer []byte, sample int, value float64) {
	if value > 0.95 {
		value = 0.95
	} else if value < -0.95 {
		value = -0.95
	}
	binary.LittleEndian.PutUint16(buffer[sample*2:], uint16(int16(value*32767)))
}
