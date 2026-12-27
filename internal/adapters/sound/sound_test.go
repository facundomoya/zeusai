package sound

import (
	"bytes"
	"testing"
)

func TestSoundsAreShortWavs(t *testing.T) {
	for name, wav := range map[string][]byte{"click": click, "confirm": confirm} {
		if !bytes.HasPrefix(wav, []byte("RIFF")) || !bytes.Contains(wav[:16], []byte("WAVE")) {
			t.Errorf("%s is not a WAV file", name)
		}
		if len(wav) > 20000 {
			t.Errorf("%s is %d bytes, want a short sound", name, len(wav))
		}
	}
}
