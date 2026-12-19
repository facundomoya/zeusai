package sound

import "os/exec"

func play(wav []byte) {
	path := file(wav)
	if path == "" {
		return
	}
	if _, err := exec.LookPath("paplay"); err == nil {
		start("paplay", path)
		return
	}
	start("aplay", "-q", path)
}
