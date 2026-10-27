package media

import "testing"

// TestSpeechBounds checks that subtitle timing comes from the TTS output rather than frame fractions.
func TestSpeechBounds(t *testing.T) {
	start, end, err := speechBounds("1\n00:00:00,100 --> 00:00:01,240\n暴雨压城\n\n2\n00:00:01,360 --> 00:00:02,870\n码头救援\n")
	if err != nil || start != 0.1 || end != 2.87 {
		t.Fatalf("speech bounds = %.2f..%.2f, %v", start, end, err)
	}
	if _, _, err = speechBounds("no speech timestamps"); err == nil {
		t.Fatal("missing TTS timing was accepted")
	}
}
