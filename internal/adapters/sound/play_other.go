//go:build !windows && !darwin && !linux

package sound

func play([]byte) {}
